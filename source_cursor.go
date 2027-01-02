package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var userQuery = regexp.MustCompile(`(?s)<user_query>(.*?)</user_query>`)

func parseCursor(path string) ([]msg, error) {
	var ms []msg
	err := eachLine(path, func(b []byte) {
		var e struct {
			Role    string `json:"role"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(b, &e) != nil || (e.Role != "user" && e.Role != "assistant") {
			return
		}
		t := text(e.Message.Content)
		if e.Role == "user" {
			if q := userQuery.FindStringSubmatch(t); q != nil {
				t = strings.TrimSpace(q[1])
			} else if strings.HasPrefix(t, "<") {
				return // konteks yang disisipkan Cursor, bukan ketikan user
			}
		}
		if t != "" {
			ms = append(ms, msg{Role: e.Role, Text: t})
		}
	})
	return ms, err
}

func cursorRef(id, path, cwd, title string, updated int64) ref {
	return ref{id, fmt.Sprint(fileStamp(path), ":", updated, ":", title), func() (session, []msg, error) {
		// transcript Cursor tidak punya waktu per pesan: pakai aktivitas terakhir sesi
		s := session{Cwd: cwd, Title: title, Last: time.UnixMilli(updated)}
		ms, err := parseCursor(path)
		lastUser(&s, ms)
		return s, ms, err
	}}
}

// listCursor menggabungkan chat CLI (meta.json) dan IDE (state.vscdb); isinya sama-sama di agent-transcripts.
func listCursor(home string) ([]ref, error) {
	files, err := filepath.Glob(filepath.Join(home, ".cursor", "projects", "*", "agent-transcripts", "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	transcripts := map[string]string{}
	for _, p := range files {
		if id := filepath.Base(filepath.Dir(p)); filepath.Base(p) == id+".jsonl" {
			transcripts[id] = p
		}
	}

	var out []ref
	metas, _ := filepath.Glob(filepath.Join(home, ".cursor", "chats", "*", "*", "meta.json"))
	for _, p := range metas {
		var m struct {
			Cwd         string `json:"cwd"`
			Title       string `json:"title"`
			UpdatedAtMs int64  `json:"updatedAtMs"`
			IsSubagent  bool   `json:"isSubagent"`
		}
		b, err := os.ReadFile(p)
		id := filepath.Base(filepath.Dir(p))
		if err != nil || json.Unmarshal(b, &m) != nil || m.IsSubagent || transcripts[id] == "" {
			continue
		}
		out = append(out, cursorRef(id, transcripts[id], m.Cwd, m.Title, m.UpdatedAtMs))
	}

	cfg, err := os.UserConfigDir()
	if err != nil {
		return out, nil
	}
	path := filepath.Join(cfg, "Cursor", "User", "globalStorage", "state.vscdb")
	if !exists(path) {
		return out, nil
	}
	db, err := openRO(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	err = query(db, func(r *sql.Rows) error {
		var id, raw string
		var updated int64
		if err := r.Scan(&id, &raw, &updated); err != nil {
			return err
		}
		var h struct {
			Name      string `json:"name"`
			IsDraft   bool   `json:"isDraft"`
			Workspace struct {
				URI struct {
					FsPath string `json:"fsPath"`
				} `json:"uri"`
			} `json:"workspaceIdentifier"`
		}
		if json.Unmarshal([]byte(raw), &h) != nil || h.IsDraft || h.Workspace.URI.FsPath == "" || transcripts[id] == "" {
			return nil
		}
		out = append(out, cursorRef(id, transcripts[id], h.Workspace.URI.FsPath, h.Name, updated))
		return nil
	}, `SELECT composerId, value, coalesce(lastUpdatedAt, createdAt, 0) FROM composerHeaders
		WHERE coalesce(isSubagent,0) = 0 AND coalesce(isArchived,0) = 0`)
	return out, err
}
