package main

// Index adalah cache SQLite: boleh dihapus kapan saja, dibangun ulang dari sumber.

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	_ "modernc.org/sqlite"
)

// schemaVersion dinaikkan jika skema ATAU cara parsing berubah, supaya index dibangun ulang.
const schemaVersion = 2

const schema = `
DROP TABLE IF EXISTS session;
DROP TABLE IF EXISTS message;
DROP TABLE IF EXISTS message_fts;
CREATE TABLE session (
  tool TEXT, id TEXT, cwd TEXT, title TEXT, last_at INTEGER, last_message TEXT,
  partial INTEGER, stamp TEXT, PRIMARY KEY (tool, id));
CREATE TABLE message (n INTEGER PRIMARY KEY, tool TEXT, id TEXT, role TEXT, ts INTEGER, text TEXT);
CREATE INDEX message_session ON message (tool, id);
CREATE VIRTUAL TABLE message_fts USING fts5(text, content='message', content_rowid='n', tokenize='trigram');
CREATE TRIGGER message_ai AFTER INSERT ON message BEGIN
  INSERT INTO message_fts(rowid, text) VALUES (new.n, new.text); END;
CREATE TRIGGER message_ad AFTER DELETE ON message BEGIN
  INSERT INTO message_fts(message_fts, rowid, text) VALUES ('delete', old.n, old.text); END;
`

type index struct {
	db   *sql.DB
	home string
}

func openIndex(home string) (*index, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, "cchat")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "index.db")
	f, err := os.OpenFile(path, os.O_CREATE, 0o600) // berisi salinan percakapan
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		db.Close()
		return nil, err
	}
	if v != schemaVersion {
		if _, err := db.Exec(fmt.Sprintf("BEGIN;%s PRAGMA user_version = %d; COMMIT;", schema, schemaVersion)); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &index{db, home}, nil
}

// printable membuang karakter kontrol (termasuk escape ANSI) dari teks sumber sebelum tampil di terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

func oneLine(s string, n int) string {
	return trunc(strings.Join(strings.Fields(printable(s)), " "), n)
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// sync menyamakan index dengan satu sumber: hanya sesi yang stamp-nya berubah yang dibaca ulang.
func (ix *index) sync(src source) error {
	refs, err := src.list(ix.home)
	if err != nil {
		return fmt.Errorf("%s: %w", src.tool, err)
	}
	have := map[string]string{}
	if err := query(ix.db, func(r *sql.Rows) error {
		var id, stamp string
		err := r.Scan(&id, &stamp)
		have[id] = stamp
		return err
	}, "SELECT id, stamp FROM session WHERE tool = ?", src.tool); err != nil {
		return err
	}

	var mu sync.Mutex
	var first error
	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if first == nil && err != nil {
			first = fmt.Errorf("%s: %w", src.tool, err)
		}
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	current := map[string]bool{}
	for _, r := range refs {
		current[r.id] = true
		if have[r.id] == r.stamp {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(r ref) {
			defer wg.Done()
			defer func() { <-sem }()
			s, ms, err := r.load()
			if err != nil {
				fail(err) // data lama di index dibiarkan
				return
			}
			s.Tool, s.ID = src.tool, r.id
			fail(ix.put(s, r.stamp, ms))
		}(r)
	}
	wg.Wait()
	for id := range have {
		if !current[id] {
			fail(ix.put(session{Tool: src.tool, ID: id}, "", nil))
		}
	}
	return first
}

// put mengganti satu sesi; stamp kosong berarti hapus.
func (ix *index) put(s session, stamp string, ms []msg) error {
	tx, err := ix.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM message WHERE tool = ? AND id = ?", s.Tool, s.ID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM session WHERE tool = ? AND id = ?", s.Tool, s.ID); err != nil {
		return err
	}
	if stamp != "" {
		// sesi tanpa pesan tetap dicatat (supaya tidak dibaca ulang), disembunyikan saat query
		if _, err := tx.Exec("INSERT INTO session VALUES (?,?,?,?,?,?,?,?)", s.Tool, s.ID, s.Cwd,
			oneLine(s.Title, 120), s.Last.UnixMilli(), oneLine(s.Message, 200), s.Partial, stamp); err != nil {
			return err
		}
		ins, err := tx.Prepare("INSERT INTO message (tool, id, role, ts, text) VALUES (?,?,?,?,?)")
		if err != nil {
			return err
		}
		defer ins.Close()
		for _, m := range ms {
			if _, err := ins.Exec(s.Tool, s.ID, m.Role, m.Time, printable(m.Text)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

const visible = "last_message <> '' AND cwd <> ''"

func (ix *index) scanSession(r *sql.Rows, extra ...any) (session, error) {
	var s session
	var last int64
	err := r.Scan(append([]any{&s.Tool, &s.ID, &s.Cwd, &s.Title, &last, &s.Message, &s.Partial}, extra...)...)
	s.Last = time.UnixMilli(last)
	s.Cwd = printable(s.Cwd)
	s.Dir = filepath.Base(s.Cwd)
	s.Rel = relHome(ix.home, s.Cwd)
	return s, err
}

func relHome(home, cwd string) string {
	rel, err := filepath.Rel(home, cwd)
	switch {
	case err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)):
		return cwd
	case rel == ".":
		return "~"
	}
	return "~/" + filepath.ToSlash(rel)
}

// sessions mengembalikan semua sesi, terbaru dulu.
func (ix *index) sessions() ([]session, error) {
	var out []session
	err := query(ix.db, func(r *sql.Rows) error {
		s, err := ix.scanSession(r)
		out = append(out, s)
		return err
	}, "SELECT tool,id,cwd,title,last_at,last_message,partial FROM session WHERE "+visible+" ORDER BY last_at DESC")
	return out, err
}

// search mencari teks di semua percakapan; Message diisi cuplikan dari pesan cocok terakhir.
func (ix *index) search(q string) ([]session, error) {
	if q = strings.TrimSpace(q); q == "" {
		return nil, nil
	}
	// trigram butuh minimal 3 karakter; di bawah itu pakai LIKE
	where, arg := "n IN (SELECT rowid FROM message_fts WHERE message_fts MATCH ?)", `"`+strings.ReplaceAll(q, `"`, `""`)+`"`
	if len([]rune(q)) < 3 {
		where, arg = `text LIKE ? ESCAPE '\'`, "%"+strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q)+"%"
	}
	var out []session
	err := query(ix.db, func(r *sql.Rows) error {
		var hit string
		s, err := ix.scanSession(r, &hit)
		s.Message = excerpt(hit, q)
		out = append(out, s)
		return err
	}, `SELECT s.tool,s.id,s.cwd,s.title,s.last_at,s.last_message,s.partial,m.text
		FROM (SELECT max(n) AS n FROM message WHERE `+where+` GROUP BY tool, id) hit
		JOIN message m ON m.n = hit.n
		JOIN session s ON s.tool = m.tool AND s.id = m.id
		WHERE `+visible+` ORDER BY s.last_at DESC`, arg)
	return out, err
}

func excerpt(text, q string) string {
	flat := []rune(strings.Join(strings.Fields(text), " "))
	low := strings.ToLower(string(flat))
	start := 0
	if i := strings.Index(low, strings.ToLower(strings.Join(strings.Fields(q), " "))); i >= 0 {
		start = max(0, len([]rune(low[:i]))-40)
	}
	start = min(start, len(flat))
	out := trunc(string(flat[start:]), 200)
	if start > 0 {
		out = "…" + out
	}
	return out
}

// messages mengembalikan isi satu percakapan, berurutan.
func (ix *index) messages(s session) ([]msg, error) {
	var out []msg
	err := query(ix.db, func(r *sql.Rows) error {
		var m msg
		err := r.Scan(&m.Role, &m.Text, &m.Time)
		out = append(out, m)
		return err
	}, "SELECT role, text, ts FROM message WHERE tool = ? AND id = ? ORDER BY n", s.Tool, s.ID)
	return out, err
}
