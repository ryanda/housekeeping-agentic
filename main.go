// cchat: TUI untuk melihat semua sesi chat Claude Code lintas folder.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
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

type session struct {
	ID      string
	Cwd     string
	Dir     string // nama direktori
	Rel     string // path relatif dari ~
	Last    time.Time
	Message string
}

// Implementasi list.Item
func (s session) FilterValue() string { return s.Dir + " " + s.Rel + " " + s.Message }
func (s session) Title() string {
	return fmt.Sprintf("%s  %s", lipgloss.NewStyle().Bold(true).Render(s.Dir),
		lipgloss.NewStyle().Faint(true).Render(s.Rel+"  ·  "+ago(s.Last)+" ("+s.Last.Local().Format("02 Jan 15:04")+")"))
}
func (s session) Description() string { return s.Message }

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

type entry struct {
	Type        string    `json:"type"`
	Cwd         string    `json:"cwd"`
	Timestamp   time.Time `json:"timestamp"`
	IsMeta      bool      `json:"isMeta"`
	IsSidechain bool      `json:"isSidechain"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

var noise = []string{"<system-reminder", "<command-", "<local-command", "Caveat:", "[Request interrupted"}

// text mengambil teks nyata dari content (string atau array block), mengabaikan tool_result & noise sistem.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return clean(s)
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	for _, b := range blocks {
		if b.Type == "text" {
			if t := clean(b.Text); t != "" {
				return t
			}
		}
	}
	return ""
}

func clean(s string) string {
	s = strings.TrimSpace(s)
	for _, n := range noise {
		if strings.HasPrefix(s, n) {
			return ""
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func parse(path, home string) (session, bool) {
	f, err := os.Open(path)
	if err != nil {
		return session{}, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 256<<20)
	s := session{ID: strings.TrimSuffix(filepath.Base(path), ".jsonl")}
	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if e.Cwd != "" && s.Cwd == "" {
			s.Cwd = e.Cwd
		}
		if e.Type != "user" || e.IsMeta || e.IsSidechain {
			continue
		}
		if t := text(e.Message.Content); t != "" {
			s.Message, s.Last = trunc(t, 200), e.Timestamp
		}
	}
	if s.Message == "" || s.Cwd == "" {
		return s, false
	}
	s.Dir = filepath.Base(s.Cwd)
	if rel, err := filepath.Rel(home, s.Cwd); err == nil && !strings.HasPrefix(rel, "..") {
		s.Rel = "~/" + rel
		if rel == "." {
			s.Rel = "~"
		}
	} else {
		s.Rel = s.Cwd
	}
	return s, true
}

func load() []session {
	home, _ := os.UserHomeDir()
	files, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "*.jsonl"))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	var out []session
	for _, p := range files {
		wg.Add(1)
		sem <- struct{}{}
		go func(p string) {
			defer wg.Done()
			defer func() { <-sem }()
			if s, ok := parse(p, home); ok {
				mu.Lock()
				out = append(out, s)
				mu.Unlock()
			}
		}(p)
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out
}

type model struct{ l list.Model }

func (m model) Init() tea.Cmd { return nil }
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.l.SetSize(msg.Width, msg.Height)
	case tea.KeyMsg:
		if m.l.FilterState() != list.Filtering {
			if sel, ok := m.l.SelectedItem().(session); ok {
				switch msg.String() {
				case "enter": // lanjutkan sesi di direktorinya
					c := exec.Command("claude", "--resume", sel.ID)
					c.Dir = sel.Cwd
					return m, tea.ExecProcess(c, func(error) tea.Msg { return nil })
				case "o": // buka direktori di Finder
					openDir(sel.Cwd)
					return m, nil
				}
			}
		}
		if msg.String() == "ctrl+c" || (msg.String() == "q" && m.l.FilterState() == list.Unfiltered) {
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.l, cmd = m.l.Update(msg)
	return m, cmd
}
func (m model) View() string { return m.l.View() }

func main() {
	plain := flag.Bool("print", false, "cetak sebagai teks, tanpa TUI")
	ver := flag.Bool("version", false, "tampilkan versi")
	flag.Parse()
	if *ver {
		fmt.Println("cchat", version)
		return
	}
	sessions := load()
	if *plain {
		for _, s := range sessions {
			fmt.Printf("%-24s %-45s %s  %s\n", s.Dir, s.Rel, s.Last.Local().Format("2006-01-02 15:04"), trunc(s.Message, 80))
		}
		return
	}
	items := make([]list.Item, len(sessions))
	for i, s := range sessions {
		items[i] = s
	}
	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = fmt.Sprintf("Claude Code — %d sesi", len(sessions))
	l.SetStatusBarItemName("sesi", "sesi")
	extra := []key.Binding{key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "resume di folder")), key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "buka di Finder"))}
	l.AdditionalShortHelpKeys = func() []key.Binding { return extra }
	l.AdditionalFullHelpKeys = l.AdditionalShortHelpKeys
	if _, err := tea.NewProgram(model{l}, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
