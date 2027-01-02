// Package recovery identifies conversations and recovers agent panes after
// a local Rex restart. Native restoration takes precedence, even when the
// chosen command belongs to a program Bront doesn't know.
package recovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sync"

	"github.com/hagmonk/bront/internal/recovery/agent"
	"github.com/hagmonk/bront/internal/recovery/proc"
	"github.com/hagmonk/bront/internal/recovery/rexcli"
	"github.com/hagmonk/bront/internal/recovery/snapshot"
)

type Identity struct {
	Agent  string `json:"agent"`
	ID     string `json:"id"`
	Cwd    string `json:"cwd"`
	Native bool   `json:"native,omitempty"`
	Reason string `json:"reason,omitempty"`
}

func identity(e snapshot.Entry) Identity {
	return Identity{Agent: e.Agent.Harness, ID: e.Agent.ID, Cwd: e.Agent.Cwd, Native: e.Agent.Native, Reason: e.Agent.Unresolved}
}

func Identify(ctx context.Context, session, block string) (Identity, error) {
	if session == "" || block == "" {
		return Identity{}, errors.New("identify requires --session and --block")
	}
	r, err := newResolver()
	if err != nil {
		return Identity{}, err
	}
	st, err := r.client.Query(ctx)
	if err != nil {
		return Identity{}, err
	}
	p, ok := st.Pane(block)
	if !ok || p.SessionID != session {
		return Identity{}, errors.New("no matching terminal in session")
	}
	e, ok, err := r.observe(p)
	if err != nil {
		return Identity{}, err
	}
	if !ok {
		return Identity{}, errors.New("no supported agent in pane")
	}
	return identity(e), nil
}

// IdentifyAll returns partial results alongside any inspection errors.
func IdentifyAll(ctx context.Context) (map[string]Identity, error) {
	r, err := newResolver()
	if err != nil {
		return nil, err
	}
	st, err := r.client.Query(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := r.observeAll(ctx, st)
	result := make(map[string]Identity, len(entries))
	for _, e := range entries {
		result[e.BlockID] = identity(e)
	}
	return result, err
}

type server interface {
	Query(context.Context) (rexcli.State, error)
	Write(context.Context, string, rexcli.Pane, string) error
	Watch(context.Context) (<-chan rexcli.Event, <-chan error)
}

type resolver struct {
	profiles  profiles
	client    server
	inspector proc.Inspector
	detectors []agent.Detector
	index     *agent.CodexIndex
}

func newResolver() (resolver, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return resolver{}, err
	}
	system := proc.System{}
	return resolver{client: rexcli.Client{}, inspector: system, detectors: []agent.Detector{
		agent.Codex{Home: home}, agent.Agy{Home: home}, agent.Pi{}, agent.Claude{Home: home}, agent.Hermes{Home: home, Inspector: system},
	}}, nil
}

// Never insert arbitrary argument, path or title text in terminal input.
var safeID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)

func (r resolver) observe(p rexcli.Pane) (snapshot.Entry, bool, error) {
	e := snapshot.Entry{BlockID: p.BlockID, SessionID: p.SessionID, WindowID: p.WindowID}
	fg := p.Foreground()
	if fg != nil {
		e.PID = fg.PID
		e.PaneCwd = fg.Cwd
	}
	if p.Native {
		e.Agent = agent.Session{Native: true, Harness: p.Agent, ID: p.ID, Cwd: e.PaneCwd}
		if !safeID.MatchString(p.ID) {
			e.Agent.ID = ""
			e.Agent.Unresolved = "Rex owns an unrecognized command"
		}
		return e, true, nil
	}
	if p.Error != "" {
		return e, false, fmt.Errorf("pane metadata unavailable for %s", p.BlockID)
	}
	if fg == nil || fg.PID <= 0 || fg.Name == "login" || p.AtShell() {
		return e, false, nil
	}
	info, err := r.inspector.Inspect(fg.PID)
	if err != nil {
		return e, false, fmt.Errorf("inspect %s: %w", p.BlockID, err)
	}
	e.ProcStart = info.Start
	s, ok, err := agent.Identify(r.detectors, agent.Observation{Pane: p, Proc: info, CodexIndex: r.index})
	if err != nil {
		return e, false, fmt.Errorf("identify %s: %w", p.BlockID, err)
	}
	if s.ID != "" && !safeID.MatchString(s.ID) {
		s.ID = ""
		s.Unresolved = "invalid conversation identifier"
	}
	if p.ResumeError != "" {
		s.Unresolved = p.ResumeError
	}
	r.profiles.capture(&s, info)
	e.Agent = s
	return e, ok, nil
}

func (r resolver) observeAll(ctx context.Context, st rexcli.State) ([]snapshot.Entry, error) {
	type result struct {
		entry snapshot.Entry
		ok    bool
		err   error
	}
	results := make([]result, len(st.Panes))
	var wg sync.WaitGroup
	for i := range min(4, len(st.Panes)) {
		wg.Go(func() {
			worker := r
			worker.index = new(agent.CodexIndex)
			defer worker.index.Close()
			for j := i; j < len(st.Panes) && ctx.Err() == nil; j += 4 {
				v := &results[j]
				v.entry, v.ok, v.err = worker.observe(st.Panes[j])
			}
		})
	}
	wg.Wait()
	var entries []snapshot.Entry
	var errs []error
	for _, v := range results {
		if v.err != nil {
			errs = append(errs, v.err)
		}
		if v.ok {
			entries = append(entries, v.entry)
		}
	}
	return entries, errors.Join(append(errs, ctx.Err())...)
}
