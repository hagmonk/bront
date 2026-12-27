package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// Claude recognizes Claude Code by its per-process registry,
// <config dir>/sessions/<pid>.json, which Claude keeps current across /clear
// and /resume. CLAUDE_CONFIG_DIR in the process environment names the config
// directory.
type Claude struct{ Home string }
type claudeRegistry struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	StartedAt int64  `json:"startedAt"`
	Kind      string `json:"kind"`
}

// Harness implements Detector.
func (Claude) Harness() string { return "claude" }

// Detect implements Detector.
func (c Claude) Detect(o Observation) (Session, bool, error) {
	pid := o.Proc.PID
	if pid <= 0 {
		return Session{}, false, nil
	}
	dir := o.Proc.Env["CLAUDE_CONFIG_DIR"]
	if dir == "" {
		dir = filepath.Join(c.Home, ".claude")
	}

	path := filepath.Join(dir, "sessions", strconv.Itoa(pid)+".json")
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return missingClaude(o)
	}
	if err != nil {
		return Session{}, false, err
	}
	var reg claudeRegistry
	if err := json.Unmarshal(b, &reg); err != nil {
		return Session{}, false, fmt.Errorf("%s: %w", path, err)
	}
	if reg.PID != pid || reg.SessionID == "" || !startedNear(time.UnixMilli(reg.StartedAt), o.Proc.Start) {
		return missingClaude(o) // a stale file left by an earlier process with this pid
	}
	s := Session{ID: reg.SessionID, Cwd: reg.Cwd}
	if s.Cwd == "" {
		s.Cwd = o.Cwd()
	}
	if !claudeTranscriptExists(dir, s.Cwd, s.ID) {
		// Started but never prompted: there is nothing to resume, so the
		// pane gets an empty Claude back, as it had.
		s.ID, s.Fresh = "", true
	}
	return s, true, nil
}

func missingClaude(o Observation) (Session, bool, error) {
	if looksLikeClaude(o) {
		return Session{Cwd: o.Cwd(), Unresolved: "Claude Code without a session registry entry for its pid"}, true, nil
	}
	return Session{}, false, nil
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

func claudeTranscriptExists(configDir, cwd, id string) bool {
	if _, err := os.Stat(filepath.Join(configDir, "projects", nonAlnum.ReplaceAllString(cwd, "-"), id+".jsonl")); err == nil {
		return true
	}
	m, _ := filepath.Glob(filepath.Join(configDir, "projects", "*", id+".jsonl"))
	return len(m) > 0
}

func looksLikeClaude(o Observation) bool {
	return len(o.Proc.Argv) > 0 && base(o.Proc.Argv[0]) == "claude"
}

func argvTail(argv []string) []string {
	if len(argv) <= 1 {
		return nil
	}
	return argv[1:]
}
