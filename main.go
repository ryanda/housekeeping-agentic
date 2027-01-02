// cchat: TUI untuk melihat, mencari, dan loncat ke folder sesi agent coding di semua folder.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// version diisi saat build rilis lewat -ldflags "-X main.version=...".
var version = "dev"

// openDir membuka folder di file manager sesuai OS.
func openDir(dir string) {
	name := map[string]string{"darwin": "open", "windows": "explorer"}[runtime.GOOS]
	if name == "" {
		name = "xdg-open"
	}
	exec.Command(name, dir).Start()
}

func (s session) FilterValue() string {
	return s.Tool + " " + s.Dir + " " + s.Rel + " " + s.Title + " " + s.Message
}
func heading(s session) string {
	info := s.Tool + "  ·  " + s.Rel + "  ·  " + ago(s.Last) + " (" + s.Last.Local().Format("02 Jan 15:04") + ")"
	if s.Partial {
		info += "  ·  isi tidak lengkap"
	}
	return fmt.Sprintf("%s  %s", lipgloss.NewStyle().Bold(true).Render(s.Dir), lipgloss.NewStyle().Faint(true).Render(info))
}

// item membungkus session karena method Title milik list bentrok dengan field Title.
type item struct{ session }

func (i item) Title() string       { return heading(i.session) }
func (i item) Description() string { return i.Message }

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "baru saja"
	case d < time.Hour:
		return fmt.Sprintf("%d mnt lalu", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d jam lalu", int(d.Hours()))
	default:
		return fmt.Sprintf("%d hari lalu", int(d.Hours()/24))
	}
}

// syncedMsg dikirim setiap satu sumber selesai disinkronkan.
type syncedMsg struct{ err error }

type model struct {
	ix       *index
	l        list.Model
	view     viewport.Model
	input    textinput.Model
	viewing  *session // percakapan yang sedang dibuka
	typing   bool     // sedang mengetik kata cari
	query    string   // hasil cari yang sedang tampil
	pending  int      // sumber yang belum selesai
	warnings []string
	jump     string // folder tujuan, dicetak setelah TUI ditutup
	w, h     int
}

func newModel(ix *index) model {
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.SetStatusBarItemName("sesi", "sesi")
	l.DisableQuitKeybindings()
	bind := func(k, help string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)) }
	extra := []key.Binding{bind("enter", "ke folder"), bind("v", "lihat"), bind("s", "cari teks"), bind("o", "file manager"), bind("q", "keluar")}
	l.AdditionalShortHelpKeys = func() []key.Binding { return extra }
	l.AdditionalFullHelpKeys = l.AdditionalShortHelpKeys
	in := textinput.New()
	in.Prompt = "Cari teks: "
	m := model{ix: ix, l: l, input: in, view: viewport.New(0, 0), pending: len(sources)}
	m.reload()
	return m
}

// reload mengisi ulang daftar dari index, mempertahankan sesi yang sedang dipilih.
func (m *model) reload() tea.Cmd {
	var ss []session
	var err error
	if m.query != "" {
		ss, err = m.ix.search(m.query)
	} else {
		ss, err = m.ix.sessions()
	}
	if err != nil {
		m.warnings = append(m.warnings, err.Error())
	}
	sel, _ := m.l.SelectedItem().(item)
	items := make([]list.Item, len(ss))
	at := -1
	for i, s := range ss {
		items[i] = item{s}
		if s.Tool == sel.Tool && s.ID == sel.ID {
			at = i
		}
	}
	cmd := m.l.SetItems(items)
	if at >= 0 && m.l.FilterState() == list.Unfiltered {
		m.l.Select(at)
	}
	m.title()
	return cmd
}

func (m *model) title() {
	t := "cchat"
	if m.query != "" {
		t += fmt.Sprintf(" · cari %q (esc: kembali)", m.query)
	}
	if m.pending > 0 {
		t += " · memperbarui…"
	}
	if n := len(m.warnings); n > 0 {
		t += " · ⚠ " + oneLine(m.warnings[n-1], 60)
	}
	m.l.Title = t
}

func (m model) Init() tea.Cmd {
	cmds := make([]tea.Cmd, len(sources))
	for i, src := range sources {
		cmds[i] = func() tea.Msg { return syncedMsg{m.ix.sync(src)} }
	}
	return tea.Batch(cmds...)
}

var (
	userStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	botStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("5"))
)

func (m *model) render() {
	ms, err := m.ix.messages(*m.viewing)
	if err != nil {
		m.view.SetContent(err.Error())
		return
	}
	var b strings.Builder
	wrap := lipgloss.NewStyle().Width(m.w)
	for _, x := range ms {
		head := botStyle.Render(m.viewing.Tool)
		switch x.Role {
		case "user":
			head = userStyle.Render("kamu")
		case "title":
			head = userStyle.Render("judul")
		}
		if x.Time > 0 {
			head += "  " + time.UnixMilli(x.Time).Format("02 Jan 15:04")
		}
		b.WriteString(head + "\n" + wrap.Render(x.Text) + "\n\n")
	}
	m.view.SetContent(b.String())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.l.SetSize(msg.Width, msg.Height-1)
		m.view.Width, m.view.Height = msg.Width, msg.Height-2
		if m.viewing != nil {
			m.render()
		}
		return m, nil
	case syncedMsg:
		m.pending--
		if msg.err != nil {
			m.warnings = append(m.warnings, msg.err.Error())
		}
		return m, m.reload()
	case tea.KeyMsg:
		k := msg.String()
		if k == "ctrl+c" {
			return m, tea.Quit
		}
		switch {
		case m.viewing != nil:
			if k == "q" || k == "esc" {
				m.viewing = nil
				return m, nil
			}
			if k == "enter" {
				return m.goTo(m.viewing.Cwd)
			}
			var cmd tea.Cmd
			m.view, cmd = m.view.Update(msg)
			return m, cmd
		case m.typing:
			switch k {
			case "enter":
				m.typing, m.query = false, strings.TrimSpace(m.input.Value())
				m.l.ResetFilter()
				cmd := m.reload()
				m.l.Select(0)
				return m, cmd
			case "esc":
				m.typing = false
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		case m.l.FilterState() != list.Filtering:
			sel, ok := m.l.SelectedItem().(item)
			switch {
			case k == "enter" && ok:
				return m.goTo(sel.Cwd)
			case k == "o" && ok:
				openDir(sel.Cwd)
				return m, nil
			case k == "v" && ok:
				m.viewing = &sel.session
				m.render()
				m.view.GotoBottom()
				return m, nil
			case k == "s":
				m.typing = true
				m.input.SetValue(m.query)
				return m, m.input.Focus()
			case k == "esc" && m.l.FilterState() == list.Unfiltered && m.query != "":
				m.query = ""
				return m, m.reload()
			case (k == "q" || k == "esc") && m.l.FilterState() == list.Unfiltered:
				return m, tea.Quit
			}
		}
	}
	var cmd tea.Cmd
	m.l, cmd = m.l.Update(msg)
	return m, cmd
}

// goTo menutup TUI dengan folder tujuan, kecuali folder itu sudah tidak ada.
func (m model) goTo(dir string) (tea.Model, tea.Cmd) {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		m.viewing = nil
		return m, m.l.NewStatusMessage("folder sudah tidak ada: " + dir)
	}
	m.jump = dir
	return m, tea.Quit
}

func (m model) View() string {
	if m.viewing != nil {
		head := lipgloss.NewStyle().Bold(true).Render(oneLine(m.viewing.Dir+"  "+m.viewing.Title, max(m.w-2, 1)))
		return head + "\n" + m.view.View() + "\n" + lipgloss.NewStyle().Faint(true).Render("↑/↓ gulir · enter ke folder · q kembali")
	}
	foot := ""
	if m.typing {
		foot = m.input.View()
	}
	return m.l.View() + "\n" + foot
}

func run() error {
	plain := flag.Bool("print", false, "cetak sebagai teks, tanpa TUI")
	ver := flag.Bool("version", false, "tampilkan versi")
	flag.Parse()
	if *ver {
		fmt.Println("cchat", version)
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	ix, err := openIndex(home)
	if err != nil {
		return err
	}
	defer ix.db.Close()

	if *plain {
		for _, src := range sources {
			if err := ix.sync(src); err != nil {
				fmt.Fprintln(os.Stderr, "peringatan:", err)
			}
		}
		ss, err := ix.sessions()
		for _, s := range ss {
			fmt.Printf("%-11s %-24s %-45s %s  %s\n", s.Tool, s.Dir, s.Rel, s.Last.Local().Format("2006-01-02 15:04"), trunc(s.Message, 80))
		}
		return err
	}

	// TUI digambar ke stderr supaya stdout hanya berisi folder tujuan: cd "$(cchat)"
	lipgloss.SetDefaultRenderer(lipgloss.NewRenderer(os.Stderr))
	userStyle, botStyle = userStyle.Renderer(lipgloss.DefaultRenderer()), botStyle.Renderer(lipgloss.DefaultRenderer())
	res, err := tea.NewProgram(newModel(ix), tea.WithAltScreen(), tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return err
	}
	if dir := res.(model).jump; dir != "" {
		fmt.Println(dir)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
