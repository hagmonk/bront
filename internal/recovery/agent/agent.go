// Package agent recognizes the coding agents that run in Rex panes and works
// out which conversation each one holds, so it can be resumed after the pane
// comes back as a bare shell.
package agent

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/hagmonk/bront/internal/recovery/proc"
	"github.com/hagmonk/bront/internal/recovery/rexcli"
)

// Observation is one pane together with its foreground process.
type Observation struct {
	Pane       rexcli.Pane
	Proc       proc.Info
	CodexIndex *CodexIndex
}

// Cwd is the foreground process's working directory as Rex reports it.
func (o Observation) Cwd() string {
	if fg := o.Pane.Foreground(); fg != nil {
		return fg.Cwd
	}
	return ""
}

// Session identifies the conversation an agent holds.
type Session struct {
	Harness            string `json:"harness"`
	Native             bool   `json:"native,omitempty"`
	Sandbox            bool   `json:"sandbox,omitempty"`
	ClaudeAccount      string `json:"claude_account,omitempty"`
	ClaudeModel        string `json:"claude_model,omitempty"`
	ClaudeEffort       string `json:"claude_effort,omitempty"`
	AgySkipPermissions bool   `json:"agy_skip_permissions,omitempty"`
	// ID is the conversation to resume. Empty with Fresh set means the agent
	// had not started a conversation yet, so it restarts empty.
	ID    string `json:"id,omitempty"`
	Fresh bool   `json:"fresh,omitempty"`
	// Cwd is the directory the agent works in.
	Cwd string `json:"cwd"`
	// MissingLock distinguishes lost evidence from conflicting agy IDs during capture.
	MissingLock bool `json:"-"`
	// Unresolved explains why the conversation could not be identified; such
	// a session is reported, never guessed at.
	Unresolved string `json:"unresolved,omitempty"`
}

// Restorable reports whether a resume command can be built.
func (s Session) Restorable() bool { return s.Unresolved == "" && (s.ID != "" || s.Fresh) }

// Detector recognizes one agent.
type Detector interface {
	// Harness names the agent: "claude", "codex", "agy", "hermes", "pi".
	Harness() string
	// Detect returns the agent's session when the observation is this agent.
	Detect(o Observation) (Session, bool, error)
}

// Identify runs detectors in order and returns the first match.
func Identify(dets []Detector, o Observation) (Session, bool, error) {
	var errs []error
	for _, d := range dets {
		s, ok, err := d.Detect(o)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", d.Harness(), err))
			continue
		}
		if ok {
			s.Harness = d.Harness()
			return s, true, nil
		}
	}
	return Session{}, false, errors.Join(errs...)
}

func base(p string) string {
	if p == "" {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), "-"), ".exe")
}

// startedNear reports whether a registry's recorded start belongs to this
// process rather than an earlier one that held the same pid.
func startedNear(recorded, process time.Time) bool {
	if recorded.IsZero() || process.IsZero() {
		return true
	}
	return !recorded.Before(process.Add(-2 * time.Second))
}

// NormalizeTitle strips spinner glyphs and status marks that agents prefix to
// their terminal title.
func NormalizeTitle(t string) string {
	return strings.TrimSpace(strings.TrimLeftFunc(t, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}))
}
