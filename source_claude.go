package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type claudeEntry struct {
	Type        string    `json:"type"`
	Cwd         string    `json:"cwd"`
	Timestamp   time.Time `json:"timestamp"`
	IsMeta      bool      `json:"isMeta"`
	IsSidechain bool      `json:"isSidechain"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

func parseClaude(path string) (session, []msg, error) {
	var s session
	var ms []msg
	err := eachLine(path, func(b []byte) {
		var e claudeEntry
		if json.Unmarshal(b, &e) != nil {
			return
		}
		if s.Cwd == "" {
			s.Cwd = e.Cwd
		}
		if (e.Type != "user" && e.Type != "assistant") || e.IsMeta || e.IsSidechain {
			return
		}
		if t := text(e.Message.Content); t != "" {
			ms = append(ms, msg{e.Type, t, e.Timestamp.UnixMilli()})
		}
	})
	lastUser(&s, ms)
	return s, ms, err
}

// desktopMeta adalah metadata sesi Claude Code milik aplikasi Claude Desktop.
type desktopMeta struct {
	CliSessionID   string `json:"cliSessionId"`
	Cwd            string `json:"cwd"`
	Title          string `json:"title"`
	LastActivityAt int64  `json:"lastActivityAt"`
	IsArchived     bool   `json:"isArchived"`
}

func desktopSessions() map[string]desktopMeta {
	out := map[string]desktopMeta{}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return out
	}
	filepath.WalkDir(filepath.Join(cfg, "Claude", "claude-code-sessions"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".json" {
			return nil
		}
		var m desktopMeta
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &m) == nil && m.CliSessionID != "" {
			out[m.CliSessionID] = m
		}
		return nil
	})
	return out
}

var slashCommand = regexp.MustCompile(`^/[A-Za-z0-9_:-]+(\s|$)`)

// history membaca ~/.claude/history.jsonl: hanya prompt user, tanpa jawaban.
func history(home string) (map[string][]msg, map[string]string) {
	prompts, cwds := map[string][]msg{}, map[string]string{}
	eachLine(filepath.Join(home, ".claude", "history.jsonl"), func(b []byte) {
		var h struct {
			Display   string `json:"display"`
			Project   string `json:"project"`
			Timestamp int64  `json:"timestamp"`
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(b, &h) != nil || h.SessionID == "" {
			return
		}
		t := clean(h.Display)
		if t == "" || slashCommand.MatchString(t) {
			return
		}
		prompts[h.SessionID] = append(prompts[h.SessionID], msg{"user", t, h.Timestamp})
		cwds[h.SessionID] = h.Project
	})
	return prompts, cwds
}

// listClaude: transcript lebih diutamakan; sesi yang transcript-nya hilang
// disusun dari metadata Desktop dan history.
func listClaude(home string) ([]ref, error) {
	files, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	desktop := desktopSessions()
	var out []ref
	seen := map[string]bool{}
	for _, p := range files {
		id := strings.TrimSuffix(filepath.Base(p), ".jsonl")
		seen[id] = true
		m := desktop[id]
		if m.IsArchived {
			continue
		}
		out = append(out, ref{id, fileStamp(p) + ":" + m.Title, func() (session, []msg, error) {
			s, ms, err := parseClaude(p)
			s.Title = m.Title
			return s, ms, err
		}})
	}

	prompts, cwds := history(home)
	ids := map[string]bool{}
	for id := range desktop {
		ids[id] = true
	}
	for id := range prompts {
		ids[id] = true
	}
	for id := range ids {
		m, ps := desktop[id], prompts[id]
		if seen[id] || m.IsArchived {
			continue
		}
		stamp := fmt.Sprintf("partial:%d:%d:%s", len(ps), m.LastActivityAt, m.Title)
		out = append(out, ref{id, stamp, func() (session, []msg, error) {
			s := session{Partial: true, Cwd: m.Cwd, Title: m.Title, Last: time.UnixMilli(m.LastActivityAt)}
			if s.Cwd == "" {
				s.Cwd = cwds[id]
			}
			s.Message = m.Title
			lastUser(&s, ps)
			if m.Title != "" {
				return s, append([]msg{{Role: "title", Text: m.Title}}, ps...), nil
			}
			return s, ps, nil
		}})
	}
	return out, nil
}
