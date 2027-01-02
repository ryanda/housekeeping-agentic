package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"
)

// Codex: daftar thread di state_5.sqlite, isinya di thread_history_1.sqlite.
// File rollout .zst tidak perlu dibuka.
func listCodex(home string) ([]ref, error) {
	statePath := filepath.Join(home, ".codex", "state_5.sqlite")
	histPath := filepath.Join(home, ".codex", "thread_history_1.sqlite")
	if !exists(statePath) || !exists(histPath) {
		return nil, nil
	}
	state, err := openRO(statePath)
	if err != nil {
		return nil, err
	}
	defer state.Close()
	hist, err := openRO(histPath)
	if err != nil {
		return nil, err
	}
	var out []ref
	err = query(state, func(r *sql.Rows) error {
		var id, cwd, title string
		var updated int64
		if err := r.Scan(&id, &cwd, &title, &updated); err != nil {
			return err
		}
		out = append(out, ref{id, fmt.Sprint(updated, ":", title), func() (session, []msg, error) {
			s := session{Cwd: cwd, Title: title, Last: time.UnixMilli(updated)}
			var ms []msg
			err := query(hist, func(r *sql.Rows) error {
				var kind, raw string
				var ts int64
				if err := r.Scan(&kind, &raw, &ts); err != nil {
					return err
				}
				// userMessage: content[].text; agentMessage: text
				var item struct {
					Text    string          `json:"text"`
					Content json.RawMessage `json:"content"`
				}
				if json.Unmarshal([]byte(raw), &item) != nil {
					return nil
				}
				role, t := "assistant", clean(item.Text)
				if kind == "userMessage" {
					role, t = "user", text(item.Content)
				}
				if t != "" {
					ms = append(ms, msg{role, t, ts})
				}
				return nil
			}, `SELECT item_type, item_json, created_at_ms FROM thread_items
				WHERE thread_id = ? AND item_type IN ('userMessage','agentMessage')
				ORDER BY rollout_ordinal`, id)
			lastUser(&s, ms)
			return s, ms, err
		}})
		return nil
	}, `SELECT id, cwd, coalesce(nullif(name,''), title), coalesce(updated_at_ms, updated_at*1000)
		FROM threads WHERE archived = 0 AND source NOT LIKE '{%'`) // source berbentuk JSON = subagent
	return out, err
}
