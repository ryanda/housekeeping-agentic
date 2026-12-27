package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestText(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"string biasa", `"halo  dunia\n lagi"`, "halo dunia lagi"},
		{"block text", `[{"type":"text","text":"  isi  pesan "}]`, "isi pesan"},
		{"tool_result diabaikan", `[{"type":"tool_result","content":"x"}]`, ""},
		{"block pertama noise, kedua valid", `[{"type":"text","text":"<system-reminder>x"},{"type":"text","text":"asli"}]`, "asli"},
		{"system-reminder", `"<system-reminder>\nrahasia"`, ""},
		{"command wrapper", `"<command-name>/model</command-name>"`, ""},
		{"local-command", `"<local-command-stdout>ok"`, ""},
		{"caveat", `"Caveat: The messages below"`, ""},
		{"interrupted", `"[Request interrupted by user]"`, ""},
		{"JSON rusak", `{{`, ""},
		{"kosong", `""`, ""},
	}
	for _, c := range cases {
		if got := text(raw(c.in)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTrunc(t *testing.T) {
	if got := trunc("abc", 5); got != "abc" {
		t.Errorf("pendek: %q", got)
	}
	if got := trunc("abcdef", 3); got != "abc…" {
		t.Errorf("panjang: %q", got)
	}
	// harus memotong per rune, bukan per byte
	if got := trunc("日本語テキスト", 3); got != "日本語…" {
		t.Errorf("multibyte: %q", got)
	}
}

func TestAgo(t *testing.T) {
	now := time.Now()
	cases := map[time.Duration]string{
		10 * time.Second: "baru saja",
		5 * time.Minute:  "5 mnt lalu",
		3 * time.Hour:    "3 jam lalu",
		50 * time.Hour:   "2 hari lalu",
	}
	for d, want := range cases {
		if got := ago(now.Add(-d)); got != want {
			t.Errorf("%v: got %q, want %q", d, got, want)
		}
	}
}

// fixture membangun satu baris jsonl.
func line(typ, cwd, ts, content string, extra string) string {
	return `{"type":"` + typ + `","cwd":"` + cwd + `","timestamp":"` + ts + `"` + extra +
		`,"message":{"content":` + content + `}}` + "\n"
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseLastUserMessage(t *testing.T) {
	home := "/Users/x"
	cwd := home + "/projects/app"
	body := line("user", cwd, "2026-12-20T10:00:00Z", `"pesan pertama"`, "") +
		line("assistant", cwd, "2026-12-20T10:01:00Z", `[{"type":"text","text":"jawaban claude"}]`, "") +
		line("user", cwd, "2026-12-20T10:02:00Z", `[{"type":"tool_result","content":"out"}]`, "") +
		line("user", cwd, "2026-12-20T10:03:00Z", `"<system-reminder>x"`, "") +
		line("user", cwd, "2026-12-20T10:04:00Z", `"meta"`, `,"isMeta":true`) +
		line("user", cwd, "2026-12-20T10:05:00Z", `"subagent"`, `,"isSidechain":true`) +
		line("user", cwd, "2026-12-20T10:06:00Z", `"pesan terakhir user"`, "") +
		line("assistant", cwd, "2026-12-20T10:07:00Z", `[{"type":"text","text":"balasan terakhir"}]`, "") +
		"bukan json\n"
	p := filepath.Join(t.TempDir(), "abc-123.jsonl")
	writeFile(t, p, body)

	s, ok := parse(p, home)
	if !ok {
		t.Fatal("parse gagal")
	}
	if s.Message != "pesan terakhir user" {
		t.Errorf("Message = %q", s.Message)
	}
	if want := time.Date(2026, 12, 20, 10, 6, 0, 0, time.UTC); !s.Last.Equal(want) {
		t.Errorf("Last = %v, want %v", s.Last, want)
	}
	if s.ID != "abc-123" || s.Dir != "app" || s.Rel != "~/projects/app" || s.Cwd != cwd {
		t.Errorf("metadata salah: %+v", s)
	}
}

func TestParseRelPath(t *testing.T) {
	home := "/Users/x"
	cases := map[string]string{
		home:                 "~",
		home + "/a/b":        "~/a/b",
		"/opt/other":         "/opt/other",
		"/Users/xyz/project": "/Users/xyz/project", // prefix mirip tapi bukan di bawah home
	}
	for cwd, want := range cases {
		p := filepath.Join(t.TempDir(), "s.jsonl")
		writeFile(t, p, line("user", cwd, "2026-12-20T10:00:00Z", `"hi"`, ""))
		s, ok := parse(p, home)
		if !ok || s.Rel != want {
			t.Errorf("cwd %s: Rel = %q (ok=%v), want %q", cwd, s.Rel, ok, want)
		}
	}
}

func TestParseSkipsSessionsWithoutUserMessage(t *testing.T) {
	dir := t.TempDir()
	// hanya balasan assistant
	a := filepath.Join(dir, "a.jsonl")
	writeFile(t, a, line("assistant", "/x", "2026-12-20T10:00:00Z", `[{"type":"text","text":"hai"}]`, ""))
	// tanpa cwd
	b := filepath.Join(dir, "b.jsonl")
	writeFile(t, b, `{"type":"user","timestamp":"2026-12-20T10:00:00Z","message":{"content":"hi"}}`+"\n")
	// kosong
	c := filepath.Join(dir, "c.jsonl")
	writeFile(t, c, "")
	for _, p := range []string{a, b, c, filepath.Join(dir, "tidak-ada.jsonl")} {
		if _, ok := parse(p, "/Users/x"); ok {
			t.Errorf("%s seharusnya dilewati", filepath.Base(p))
		}
	}
}

// Regresi: baris sangat panjang (mis. tool_result besar) tidak boleh menggagalkan scanner
// sehingga pesan user sesudahnya hilang.
func TestParseHandlesVeryLongLine(t *testing.T) {
	cwd := "/Users/x/p"
	big := strings.Repeat("a", 3<<20)
	body := line("user", cwd, "2026-12-20T10:00:00Z", `"sebelum"`, "") +
		line("assistant", cwd, "2026-12-20T10:01:00Z", `[{"type":"text","text":"`+big+`"}]`, "") +
		line("user", cwd, "2026-12-20T10:02:00Z", `"sesudah baris besar"`, "")
	p := filepath.Join(t.TempDir(), "big.jsonl")
	writeFile(t, p, body)
	s, ok := parse(p, "/Users/x")
	if !ok || s.Message != "sesudah baris besar" {
		t.Errorf("got %q ok=%v", s.Message, ok)
	}
}

func TestParseTruncatesLongMessage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, p, line("user", "/x", "2026-12-20T10:00:00Z", `"`+strings.Repeat("z", 500)+`"`, ""))
	s, _ := parse(p, "/")
	if n := len([]rune(s.Message)); n != 201 { // 200 + "…"
		t.Errorf("panjang = %d", n)
	}
}

func TestLoadSortsAcrossProjects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	pr := filepath.Join(home, ".claude", "projects")
	mk := func(proj, id, cwd, ts, msg string) {
		writeFile(t, filepath.Join(pr, proj, id+".jsonl"), line("user", cwd, ts, `"`+msg+`"`, ""))
	}
	mk("-p-old", "s1", home+"/old", "2026-12-01T00:00:00Z", "lama")
	mk("-p-new", "s2", home+"/new", "2026-12-25T00:00:00Z", "baru")
	mk("-p-new", "s3", home+"/new", "2026-12-10T00:00:00Z", "tengah") // folder sama, sesi berbeda → muncul terpisah
	writeFile(t, filepath.Join(pr, "-p-empty", "s4.jsonl"), "")

	got := load()
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	for i, want := range []string{"baru", "tengah", "lama"} {
		if got[i].Message != want {
			t.Errorf("urutan[%d] = %q, want %q", i, got[i].Message, want)
		}
	}
	if got[0].Rel != "~/new" {
		t.Errorf("Rel = %q", got[0].Rel)
	}
}

func TestLoadEmptyHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if got := load(); len(got) != 0 {
		t.Errorf("len = %d, want 0", len(got))
	}
}

func TestSessionListItem(t *testing.T) {
	s := session{Dir: "app", Rel: "~/p/app", Message: "cari bug login", Last: time.Now()}
	if s.Description() != "cari bug login" {
		t.Errorf("Description = %q", s.Description())
	}
	for _, want := range []string{"app", "~/p/app", "cari bug login"} {
		if !strings.Contains(s.FilterValue(), want) {
			t.Errorf("FilterValue tidak memuat %q", want)
		}
	}
	if !strings.Contains(s.Title(), "app") || !strings.Contains(s.Title(), "~/p/app") {
		t.Errorf("Title = %q", s.Title())
	}
}
