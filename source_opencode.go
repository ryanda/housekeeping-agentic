package main

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"time"
)

// ponytail: tabel session_v2 sengaja tidak dibaca (tidak lagi diisi opencode 2.6).
func listOpencode(home string) ([]ref, error) {
	path := filepath.Join(home, ".local", "share", "opencode", "opencode.db")
	if !exists(path) {
		return nil, nil
	}
	db, err := openRO(path)
	if err != nil {
		return nil, err
	}
	// db dipakai lagi oleh load(), jadi tidak ditutup; koneksi idle dilepas saat proses selesai.
	var out []ref
	err = query(db, func(r *sql.Rows) error {
		var id, cwd, title string
		var updated, last int64
		if err := r.Scan(&id, &cwd, &title, &updated, &last); err != nil {
			return err
		}
		out = append(out, ref{id, fmt.Sprint(updated, ":", last, ":", title), func() (session, []msg, error) {
			s := session{Cwd: cwd, Title: title, Last: time.UnixMilli(updated)}
			var ms []msg
			err := query(db, func(r *sql.Rows) error {
				var m msg
				if err := r.Scan(&m.Role, &m.Text, &m.Time); err != nil {
					return err
				}
				if m.Text = clean(m.Text); m.Text != "" {
					ms = append(ms, m)
				}
				return nil
			}, `SELECT json_extract(m.data,'$.role'), coalesce(json_extract(p.data,'$.text'),''), m.time_created
				FROM message m JOIN part p ON p.message_id = m.id
				WHERE m.session_id = ? AND json_extract(p.data,'$.type') = 'text'
				  AND json_extract(p.data,'$.synthetic') IS NOT 1
				ORDER BY m.time_created, m.id, p.id`, id)
			lastUser(&s, ms)
			return s, ms, err
		}})
		return nil
	}, `SELECT id, directory, title, time_updated,
		coalesce((SELECT max(time_created) FROM message WHERE session_id = s.id), 0)
		FROM session s WHERE parent_id IS NULL AND time_archived IS NULL`)
	return out, err
}
