package main

// Tipe dan helper bersama semua sumber sesi. Semua sumber hanya dibaca.

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type msg struct {
	Role string // "user", "assistant", atau "title"
	Text string
	Time int64 // unix milidetik, 0 jika tidak diketahui
}

type session struct {
	Tool, ID, Cwd, Title string
	Dir, Rel             string // diturunkan dari Cwd saat dibaca dari index
	Last                 time.Time
	Message              string // pesan user terakhir (atau cuplikan hasil cari)
	Partial              bool   // transcript sudah hilang, isi tidak lengkap
}

// ref adalah satu sesi di sumber: load hanya dipanggil jika stamp berubah.
type ref struct {
	id, stamp string
	load      func() (session, []msg, error)
}

type source struct {
	tool string
	// list mengembalikan semua sesi yang boleh tampil (yang diarsipkan tidak ikut).
	// Sumber yang tidak terpasang mengembalikan nil, nil.
	list func(home string) ([]ref, error)
}

var sources = []source{
	{"claude", listClaude},
	{"pi", listPi},
	{"commandcode", listCommandCode},
	{"opencode", listOpencode},
	{"codex", listCodex},
	{"cursor", listCursor},
}

var noise = []string{"<system-reminder", "<command-", "<local-command", "<environment_context", "<skill", "<ide_", "<task-notification", "<bash-", "<in-app-browser-context", "Caveat:", "[Request interrupted"}

// clean membuang teks sistem yang bukan pesan user/asisten.
func clean(s string) string {
	s = strings.TrimSpace(s)
	for _, n := range noise {
		if strings.HasPrefix(s, n) {
			return ""
		}
	}
	return s
}

// text mengambil teks nyata dari content (string atau array block), tanpa tool_result & thinking.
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
	var out []string
	for _, b := range blocks {
		if b.Type == "text" {
			if t := clean(b.Text); t != "" {
				out = append(out, t)
			}
		}
	}
	return strings.Join(out, "\n")
}

// eachLine memanggil fn untuk tiap baris; buffer besar karena baris transcript bisa puluhan MB.
func eachLine(path string, fn func([]byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 256<<20)
	for sc.Scan() {
		fn(sc.Bytes())
	}
	return sc.Err()
}

func fileStamp(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", fi.ModTime().UnixNano(), fi.Size())
}

// lastUser mengisi Last dan Message dari pesan user terakhir.
func lastUser(s *session, ms []msg) {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].Role == "user" {
			s.Message = ms[i].Text
			if ms[i].Time > 0 {
				s.Last = time.UnixMilli(ms[i].Time)
			}
			return
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// openRO membuka database milik aplikasi lain tanpa menulis apa pun.
func openRO(path string) (*sql.DB, error) {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // Windows: file:///C:/...
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=busy_timeout(5000)"}
	return sql.Open("sqlite", u.String())
}

// query menjalankan q dan memanggil scan untuk tiap baris.
func query(db *sql.DB, scan func(*sql.Rows) error, q string, args ...any) error {
	rows, err := db.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
