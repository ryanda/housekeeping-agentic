package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestText(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"string", `" halo dunia "`, "halo dunia"},
		{"semua block text digabung", `[{"type":"text","text":"a"},{"type":"thinking","text":"x"},{"type":"text","text":"b"}]`, "a\nb"},
		{"tool_result diabaikan", `[{"type":"tool_result","content":"x"}]`, ""},
		{"noise dilewati", `[{"type":"text","text":"<system-reminder>x"},{"type":"text","text":"asli"}]`, "asli"},
		{"konteks IDE", `[{"type":"text","text":"<ide_opened_file>x"},{"type":"text","text":"asli"}]`, "asli"},
		{"notifikasi task", `"<task-notification>x"`, ""},
		{"tempelan tetap pesan user", `"<pasted_content>x"`, "<pasted_content>x"},
		{"command", `"<command-name>/model</command-name>"`, ""},
		{"caveat", `"Caveat: The messages below"`, ""},
		{"interrupted", `"[Request interrupted by user]"`, ""},
		{"JSON rusak", `{{`, ""},
	}
	for _, c := range cases {
		if got := text(json.RawMessage(c.in)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestHelpers(t *testing.T) {
	if got := trunc("日本語テキスト", 3); got != "日本語…" {
		t.Errorf("trunc: %q", got)
	}
	if got := oneLine("a \x1b[31m b\n\tc", 50); got != "a [31m b c" {
		t.Errorf("escape terminal harus dibuang: %q", got)
	}
	for cwd, want := range map[string]string{"/h/x": "~", "/h/x/a/b": "~/a/b", "/h/xyz": "/h/xyz", "/opt": "/opt"} {
		if got := relHome("/h/x", cwd); got != want {
			t.Errorf("relHome(%s) = %q, want %q", cwd, got, want)
		}
	}
	if got := ago(time.Now().Add(-50 * time.Hour)); got != "2 hari lalu" {
		t.Errorf("ago: %q", got)
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func execDB(t *testing.T, path string, stmts ...string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// testHome menyiapkan HOME palsu dan index kosong.
func testHome(t *testing.T) (string, *index) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("LocalAppData", filepath.Join(home, "localappdata"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	ix, err := openIndex(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ix.db.Close() })
	return home, ix
}

func syncAll(t *testing.T, ix *index) map[string]session {
	t.Helper()
	for _, src := range sources {
		if err := ix.sync(src); err != nil {
			t.Fatal(err)
		}
	}
	ss, err := ix.sessions()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]session{}
	for _, s := range ss {
		out[s.Tool+"/"+s.ID] = s
	}
	return out
}

func claudeLine(typ, cwd, ts, content, extra string) string {
	return `{"type":"` + typ + `","cwd":"` + cwd + `","timestamp":"` + ts + `"` + extra + `,"message":{"content":` + content + `}}` + "\n"
}

func TestClaude(t *testing.T) {
	home, ix := testHome(t)
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	pr := filepath.Join(home, ".claude", "projects", "p")
	cwd := home + "/app"
	const ts = "2026-12-20T10:00:00Z"
	main := filepath.Join(pr, "s1.jsonl")
	write(t, main, claudeLine("user", cwd, ts, `"pertama"`, "")+
		claudeLine("user", cwd, ts, `[{"type":"tool_result","content":"out"}]`, "")+
		claudeLine("user", cwd, ts, `"meta"`, `,"isMeta":true`)+
		claudeLine("user", cwd, ts, `"subagent"`, `,"isSidechain":true`)+
		claudeLine("user", cwd, "2026-12-20T10:06:00Z", `"terakhir"`, "")+
		claudeLine("assistant", cwd, ts, `[{"type":"text","text":"`+strings.Repeat("a", 3<<20)+` jawaban kunci"}]`, "")+
		"bukan json\n")
	write(t, filepath.Join(pr, "arsip.jsonl"), claudeLine("user", cwd, ts, `"rahasia"`, ""))
	write(t, filepath.Join(pr, "kosong.jsonl"), "")
	meta := func(id, extra string) {
		write(t, filepath.Join(cfg, "Claude", "claude-code-sessions", "a", "b", "local_"+id+".json"),
			`{"cliSessionId":"`+id+`","cwd":"`+cwd+`","lastActivityAt":1000,"title":"judul `+id+`"`+extra+`}`)
	}
	meta("arsip", `,"isArchived":true`)
	meta("hilang", "")
	write(t, filepath.Join(home, ".claude", "history.jsonl"),
		`{"sessionId":"lama","project":"`+cwd+`","timestamp":2000,"display":"prompt lama"}`+"\n"+
			`{"sessionId":"lama","project":"`+cwd+`","timestamp":3000,"display":"/exit"}`+"\n"+
			`{"sessionId":"s1","project":"`+cwd+`","timestamp":4000,"display":"tidak dipakai"}`+"\n")

	got := syncAll(t, ix)
	if len(got) != 3 {
		t.Fatalf("sesi = %v", got)
	}
	if s := got["claude/s1"]; s.Message != "terakhir" || s.Partial || s.Dir != "app" || s.Rel != "~/app" {
		t.Errorf("s1 = %+v", s)
	}
	if s := got["claude/hilang"]; !s.Partial || s.Message != "judul hilang" {
		t.Errorf("hilang = %+v", s)
	}
	if s := got["claude/lama"]; !s.Partial || s.Message != "prompt lama" {
		t.Errorf("lama = %+v", s)
	}

	find := func(q string, want int) {
		t.Helper()
		ss, err := ix.search(q)
		if err != nil || len(ss) != want {
			t.Errorf("search(%q) = %d hasil, err %v; want %d", q, len(ss), err, want)
		}
	}
	find("KUNCI", 1) // jawaban asisten, tidak peka huruf besar
	find("ku", 1)    // lebih pendek dari trigram
	find(`"); DROP`, 0)
	find("%", 0)
	find("rahasia", 0)
	find("judul hilang", 1)

	// inkremental: file berubah dibaca ulang, file hilang dibuang dari index dan FTS
	write(t, main, claudeLine("user", cwd, "2026-12-21T10:00:00Z", `"pengganti"`, ""))
	if s := syncAll(t, ix)["claude/s1"]; s.Message != "pengganti" {
		t.Errorf("setelah ubah: %+v", s)
	}
	find("jawaban kunci", 0)
	os.Remove(main)
	meta("hilang", `,"isArchived":true`)
	got = syncAll(t, ix)
	if _, ok := got["claude/hilang"]; ok {
		t.Error("sesi yang baru diarsipkan masih tampil")
	}
	find("pengganti", 0)
}

func TestPiAndCommandCode(t *testing.T) {
	home, ix := testHome(t)
	body := `{"type":"session","id":"abc","cwd":"/w","timestamp":"2026-12-20T10:00:00Z"}` + "\n" +
		`{"type":"message","timestamp":"2026-12-20T10:01:00Z","message":{"role":"user","content":[{"type":"text","text":"tanya"}]}}` + "\n" +
		`{"type":"message","timestamp":"2026-12-20T10:02:00Z","message":{"role":"user","content":[{"type":"tool_result","content":"x"}]}}` + "\n" +
		`{"type":"message","timestamp":"2026-12-20T10:03:00Z","message":{"role":"user","meta":{"source":"background-agent:1"},"content":[{"type":"text","text":"otomatis"}]}}` + "\n"
	write(t, filepath.Join(home, ".pi", "agent", "sessions", "d", "2026_abc.jsonl"), body)
	cc := filepath.Join(home, ".commandcode", "projects", "d")
	write(t, filepath.Join(cc, "u1.jsonl"), body)
	write(t, filepath.Join(cc, "u1.checkpoints.jsonl"), body)
	write(t, filepath.Join(cc, "u1.meta.json"), `{"title":"Judul"}`)

	got := syncAll(t, ix)
	if len(got) != 2 || got["pi/abc"].Message != "tanya" || got["commandcode/u1"].Title != "Judul" || got["commandcode/u1"].Message != "tanya" {
		t.Errorf("got %+v", got)
	}
}

func TestOpencode(t *testing.T) {
	home, ix := testHome(t)
	execDB(t, filepath.Join(home, ".local", "share", "opencode", "opencode.db"),
		`CREATE TABLE session (id TEXT, parent_id TEXT, directory TEXT, title TEXT, time_updated INT, time_archived INT)`,
		`CREATE TABLE message (id TEXT, session_id TEXT, time_created INT, data TEXT)`,
		`CREATE TABLE part (id TEXT, message_id TEXT, data TEXT)`,
		`INSERT INTO session VALUES ('a',NULL,'/w','T',5,NULL),('sub','a','/w','T',5,NULL),('old',NULL,'/w','T',5,9)`,
		`INSERT INTO message VALUES ('m1','a',1,'{"role":"user"}'),('m2','sub',1,'{"role":"user"}'),('m3','old',1,'{"role":"user"}')`,
		`INSERT INTO part VALUES ('p1','m1','{"type":"text","text":"halo"}'),('p2','m1','{"type":"text","text":"sisipan","synthetic":true}'),
			('p3','m2','{"type":"text","text":"sub"}'),('p4','m3','{"type":"text","text":"arsip"}')`)
	got := syncAll(t, ix)
	if len(got) != 1 || got["opencode/a"].Message != "halo" {
		t.Errorf("got %+v", got)
	}
}

func TestCodex(t *testing.T) {
	home, ix := testHome(t)
	execDB(t, filepath.Join(home, ".codex", "state_5.sqlite"),
		`CREATE TABLE threads (id TEXT, cwd TEXT, title TEXT, name TEXT, updated_at INT, updated_at_ms INT, archived INT, source TEXT)`,
		`INSERT INTO threads VALUES ('a','/w','T',NULL,1,1000,0,'vscode'),('old','/w','T',NULL,1,1000,1,'vscode'),('sub','/w','T',NULL,1,1000,0,'{"subagent":1}')`)
	execDB(t, filepath.Join(home, ".codex", "thread_history_1.sqlite"),
		`CREATE TABLE thread_items (thread_id TEXT, item_type TEXT, item_json TEXT, created_at_ms INT, rollout_ordinal INT)`,
		`INSERT INTO thread_items VALUES ('a','userMessage','{"content":[{"type":"text","text":"tanya"}]}',1000,1),
			('a','agentMessage','{"text":"jawab codex"}',2000,2),('old','userMessage','{"content":[{"type":"text","text":"x"}]}',1,1),
			('sub','userMessage','{"content":[{"type":"text","text":"x"}]}',1,1)`)
	got := syncAll(t, ix)
	if len(got) != 1 || got["codex/a"].Message != "tanya" {
		t.Errorf("got %+v", got)
	}
	if ss, _ := ix.search("jawab codex"); len(ss) != 1 {
		t.Errorf("jawaban tidak ter-index")
	}
}

func TestCursor(t *testing.T) {
	home, ix := testHome(t)
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"cli", "ide", "old"} {
		write(t, filepath.Join(home, ".cursor", "projects", "p", "agent-transcripts", id, id+".jsonl"),
			`{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>t</timestamp>\n<user_query>\nhalo `+id+`\n</user_query>"}]}}`+"\n"+
				`{"role":"user","message":{"content":[{"type":"text","text":"<dynamic_tools>x</dynamic_tools>"}]}}`+"\n")
	}
	write(t, filepath.Join(home, ".cursor", "chats", "h", "cli", "meta.json"), `{"cwd":"/w","updatedAtMs":5}`)
	head := `'{"workspaceIdentifier":{"uri":{"fsPath":"/w"}}}'`
	execDB(t, filepath.Join(cfg, "Cursor", "User", "globalStorage", "state.vscdb"),
		`CREATE TABLE composerHeaders (composerId TEXT, value TEXT, lastUpdatedAt INT, createdAt INT, isSubagent INT, isArchived INT)`,
		`INSERT INTO composerHeaders VALUES ('ide',`+head+`,5,1,0,0),('old',`+head+`,5,1,0,1)`)
	got := syncAll(t, ix)
	if len(got) != 2 || got["cursor/cli"].Message != "halo cli" || got["cursor/ide"].Message != "halo ide" {
		t.Errorf("got %+v", got)
	}
}

func press(m model, k string) (model, tea.Cmd) {
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	}
	res, cmd := m.Update(msg)
	return res.(model), cmd
}

func TestTUI(t *testing.T) {
	home, ix := testHome(t)
	write(t, filepath.Join(home, ".claude", "projects", "p", "s1.jsonl"),
		claudeLine("user", home, "2026-12-20T10:00:00Z", `"cari bug login"`, ""))
	syncAll(t, ix)
	m := newModel(ix)
	res, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = res.(model)

	m, _ = press(m, "v")
	if m.viewing == nil || !strings.Contains(m.View(), "cari bug login") {
		t.Fatalf("v tidak membuka percakapan:\n%s", m.View())
	}
	m, _ = press(m, "q")
	m, _ = press(m, "s")
	for _, r := range "tidakada" {
		m, _ = press(m, string(r))
	}
	m, _ = press(m, "enter")
	if m.query != "tidakada" || len(m.l.Items()) != 0 {
		t.Errorf("cari: query=%q items=%d", m.query, len(m.l.Items()))
	}
	m, _ = press(m, "esc")
	if m.query != "" || len(m.l.Items()) != 1 {
		t.Fatalf("esc harus kembali ke daftar penuh")
	}
	m, cmd := press(m, "enter")
	if m.jump != home || cmd == nil {
		t.Errorf("jump = %q", m.jump)
	}
	m.jump = ""
	res, _ = m.goTo(filepath.Join(home, "tidak-ada"))
	if res.(model).jump != "" {
		t.Error("folder hilang tidak boleh jadi tujuan")
	}
}
