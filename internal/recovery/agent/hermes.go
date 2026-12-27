package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/hagmonk/bront/internal/recovery/proc"
)

// Hermes recognizes Hermes by its live-session leases,
// <HERMES_HOME>/runtime/active_sessions.json, whose pid may be a descendant
// of the pane's foreground process (the hermes launcher is a shell script).
type Hermes struct {
	Home      string
	Inspector proc.Inspector
}

type hermesLeases struct {
	Entries []struct {
		PID              int     `json:"pid"`
		SessionID        string  `json:"session_id"`
		ProcessStartTime float64 `json:"process_start_time"`
	} `json:"entries"`
}

// Harness implements Detector.
func (Hermes) Harness() string { return "hermes" }

// Detect implements Detector.
func (h Hermes) Detect(o Observation) (Session, bool, error) {
	home := o.Proc.Env["HERMES_HOME"]
	if home == "" {
		home = filepath.Join(h.Home, ".hermes")
	}
	path := filepath.Join(home, "runtime", "active_sessions.json")
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	var leases hermesLeases
	if err := json.Unmarshal(b, &leases); err != nil {
		return Session{}, false, fmt.Errorf("%s: %w", path, err)
	}
	var id string
	for _, e := range leases.Entries {
		if e.PID == 0 || e.SessionID == "" {
			continue
		}
		info, ok := h.descendantOf(e.PID, o.Proc.PID)
		if !ok {
			continue
		}
		sec, frac := math.Modf(e.ProcessStartTime)
		if !startedNear(time.Unix(int64(sec), int64(frac*1e9)), info.Start) {
			continue
		}
		if id != "" && id != e.SessionID {
			return Session{Cwd: o.Cwd(), Unresolved: "conflicting Hermes leases"}, true, nil
		}
		id = e.SessionID
	}
	return Session{Cwd: o.Cwd(), ID: id}, id != "", nil
}

// descendantOf reports whether pid is root or descends from it within a few
// generations, returning pid's process info.
func (h Hermes) descendantOf(pid, root int) (proc.Info, bool) {
	if h.Inspector == nil {
		return proc.Info{}, false
	}
	info, err := h.Inspector.Inspect(pid)
	if err != nil {
		return proc.Info{}, false
	}
	cur := info
	for range 8 {
		if cur.PID == root {
			return info, true
		}
		if cur.PPID <= 1 {
			return proc.Info{}, false
		}
		if cur, err = h.Inspector.Inspect(cur.PPID); err != nil {
			return proc.Info{}, false
		}
	}
	return proc.Info{}, false
}
