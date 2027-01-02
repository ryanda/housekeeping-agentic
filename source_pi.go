package main

// pi dan commandcode memakai format transcript yang sama.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func parsePi(path string) (session, []msg, error) {
	var s session
	var ms []msg
	err := eachLine(path, func(b []byte) {
		var e struct {
			Type      string    `json:"type"`
			Cwd       string    `json:"cwd"`
			Name      string    `json:"name"`
			Timestamp time.Time `json:"timestamp"`
			Message   struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
				Meta    struct {
					Source string `json:"source"`
				} `json:"meta"`
			} `json:"message"`
		}
		if json.Unmarshal(b, &e) != nil {
			return
		}
		switch e.Type {
		case "session":
			s.Cwd = e.Cwd
		case "session_info":
			s.Title = e.Name
		case "message":
			role := e.Message.Role
			if (role != "user" && role != "assistant") || strings.HasPrefix(e.Message.Meta.Source, "background-agent:") {
				return
			}
			if t := text(e.Message.Content); t != "" {
				ms = append(ms, msg{role, t, e.Timestamp.UnixMilli()})
			}
		}
	})
	lastUser(&s, ms)
	return s, ms, err
}

func listPi(home string) ([]ref, error) {
	files, err := filepath.Glob(filepath.Join(home, ".pi", "agent", "sessions", "*", "*.jsonl"))
	var out []ref
	for _, p := range files {
		// ID ada di baris header; nama file berbentuk <waktu>_<id>.jsonl.
		id := strings.TrimSuffix(filepath.Base(p), ".jsonl")
		if _, after, ok := strings.Cut(id, "_"); ok {
			id = after
		}
		out = append(out, ref{id, fileStamp(p), func() (session, []msg, error) { return parsePi(p) }})
	}
	return out, err
}

func listCommandCode(home string) ([]ref, error) {
	files, err := filepath.Glob(filepath.Join(home, ".commandcode", "projects", "*", "*.jsonl"))
	var out []ref
	for _, p := range files {
		if strings.HasSuffix(p, ".checkpoints.jsonl") {
			continue
		}
		base := strings.TrimSuffix(p, ".jsonl")
		meta := base + ".meta.json"
		out = append(out, ref{filepath.Base(base), fileStamp(p) + fileStamp(meta), func() (session, []msg, error) {
			s, ms, err := parsePi(p)
			var m struct {
				Title string `json:"title"`
			}
			if b, e := os.ReadFile(meta); e == nil && json.Unmarshal(b, &m) == nil && m.Title != "" {
				s.Title = m.Title
			}
			return s, ms, err
		}})
	}
	return out, err
}
