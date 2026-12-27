// Package rexcli talks to a Rex server through the installed rex CLI: one Lua
// probe for a full snapshot of terminal panes, a long-running Lua watcher for
// change events, and the terminal write method for typing into a pane.
//
// Every invocation passes --autostart=false. The daemon must never start a
// Rex server: during logout or shutdown that would resurrect an empty server
// whose snapshot then replaces the real one.
package rexcli

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed probe.lua
var probeLua string

//go:embed watch.lua
var watchLua string

// Process is one process as Rex reports it.
type Process struct {
	Script      string `json:"script"`
	PID         int    `json:"pid"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Argv0       string `json:"argv0"`
	InvokedPath string `json:"invoked_path"`
	Cwd         string `json:"cwd"`
}

// ProcessState is the terminal's process method result.
type ProcessState struct {
	Child      *Process  `json:"child"`
	Foreground *Process  `json:"foreground"`
	Ancestors  []Process `json:"ancestors"`
}

// Title is the terminal's title method result.
type Title struct {
	Title string `json:"title"`
	Owner *struct {
		PID  int    `json:"pid"`
		Name string `json:"name"`
	} `json:"owner"`
}

// Pane is one terminal block and what runs in it.
type Pane struct {
	Native      bool   `json:"native"`
	Agent       string `json:"agent"`
	ID          string `json:"id"`
	ResumeError string `json:"resume_error"`

	SessionID    string        `json:"session_id"`
	SessionLabel string        `json:"session"`
	WindowID     string        `json:"window_id"`
	WindowLabel  string        `json:"window"`
	BlockID      string        `json:"block_id"`
	Label        string        `json:"label"`
	Process      *ProcessState `json:"process"`
	Title        *Title        `json:"title"`
	Error        string        `json:"error"`
}

// Foreground returns the pane's foreground process, or nil.
func (p Pane) Foreground() *Process {
	if p.Process == nil {
		return nil
	}
	return p.Process.Foreground
}

// TitleText returns the pane title, or "".
func (p Pane) TitleText() string {
	if p.Title == nil {
		return ""
	}
	return p.Title.Title
}

// AtShell requires a recognized shell launched directly by Rex or by its
// login wrapper. A picker can launch an agent as the terminal's own child,
// and login itself can briefly own the foreground during startup.
func (p Pane) AtShell() bool {
	if p.Error != "" || p.Process == nil || p.Process.Foreground == nil || p.Process.Child == nil {
		return false
	}
	fg, child := p.Process.Foreground, p.Process.Child
	if fg.PID <= 0 || child.PID <= 0 || (fg.Path != "" && filepath.Base(fg.Path) != fg.Name) {
		return false
	}
	switch strings.ToLower(fg.Name) {
	case "pwsh.exe", "powershell.exe", "cmd.exe", "bash", "zsh", "sh", "dash", "ksh", "fish":
	default:
		return false
	}
	if fg.PID == child.PID {
		return child.Name == fg.Name
	}
	return child.Name == "login" && len(p.Process.Ancestors) > 0 && p.Process.Ancestors[0].PID == child.PID
}

// State is one snapshot of the server.
type State struct {
	InstanceID string `json:"instance_id"`
	Panes      []Pane `json:"-"`
}

// UnmarshalJSON accepts Lua's encoding of an empty panes table as {}.
func (s *State) UnmarshalJSON(b []byte) error {
	var raw struct {
		InstanceID string          `json:"instance_id"`
		Panes      json.RawMessage `json:"panes"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	s.InstanceID = raw.InstanceID
	s.Panes = nil
	trimmed := bytes.TrimSpace(raw.Panes)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("{}")) || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	return json.Unmarshal(trimmed, &s.Panes)
}

// Pane returns the pane with blockID.
func (s State) Pane(blockID string) (Pane, bool) {
	for _, p := range s.Panes {
		if p.BlockID == blockID {
			return p, true
		}
	}
	return Pane{}, false
}

// Event is one line from the watcher.
type Event struct {
	Name      string `json:"event"`
	SessionID string `json:"session_id"`
	BlockID   string `json:"block_id"`
}

type binaryKey struct{}

// WithBinary scopes an installed Rex CLI to this invocation. Leave the agent
// search path alone, including when a fork starts a second process.
func WithBinary(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, binaryKey{}, path)
}

func Binary(ctx context.Context) string {
	if path, ok := ctx.Value(binaryKey{}).(string); ok {
		return path
	}
	return "rex"
}

// Client runs the rex CLI.
type Client struct {
	// Bin is the rex executable; "rex" resolves on PATH.
	Bin string
	// Server, when set, is passed as -S (a host label or server address).
	Server string
	// Timeout bounds each non-streaming call.
	Timeout time.Duration
}

func (c Client) command(ctx context.Context, args ...string) *exec.Cmd {
	bin := c.Bin
	if bin == "" {
		bin = Binary(ctx)
	}
	full := []string{"--autostart=false"}
	if c.Server != "" {
		full = append(full, "-S", c.Server)
	}
	return exec.CommandContext(ctx, bin, append(full, args...)...)
}

func (c Client) run(ctx context.Context, stdin string, args ...string) ([]byte, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := c.command(ctx, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("rex %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// Query snapshots every terminal pane on the server.
func (c Client) Query(ctx context.Context) (State, error) {
	out, err := c.run(ctx, probeLua, "do", "-", "--json")
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(out, &st); err != nil {
		return State{}, fmt.Errorf("rex probe: decoding %d bytes: %w", len(out), err)
	}
	if st.InstanceID == "" {
		return State{}, errors.New("rex probe: server reported no instance_id")
	}
	return st, nil
}

// Write checks the expected instance, local host, shell and native owner in
// the same Rex invocation that sends the command.
func (c Client) Write(ctx context.Context, instance string, p Pane, data string) error {
	if !p.AtShell() {
		return errors.New("target is not its own shell")
	}
	fg := p.Foreground()
	args, err := json.Marshal(map[string]any{"dispatch": map[string]any{
		"instance_id": instance, "session_id": p.SessionID, "block_id": p.BlockID,
		"pid": fg.PID, "name": fg.Name, "child": p.Process.Child.PID, "cwd": fg.Cwd, "data": data,
	}})
	if err != nil {
		return err
	}
	out, err := c.run(ctx, probeLua, "do", "-", "--json", "--args", string(args))
	if err != nil {
		return err
	}
	var result struct {
		Written int `json:"bytes_written"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return err
	}
	if result.Written != len(data) {
		return fmt.Errorf("queued %d of %d bytes", result.Written, len(data))
	}
	return nil
}

// Watch streams change events until ctx ends or the server goes away. The
// returned error channel receives exactly one value (nil on ctx cancel) after
// the event channel closes.
func (c Client) Watch(ctx context.Context) (<-chan Event, <-chan error) {
	events := make(chan Event, 64)
	done := make(chan error, 1)
	cmd := c.command(ctx, "do", "--all", "-")
	cmd.Stdin = strings.NewReader(watchLua)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		close(events)
		done <- fmt.Errorf("rex watch: %w", err)
		return events, done
	}
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 || line[0] != '{' {
				continue // "listening: …" banner and other prose
			}
			var ev Event
			if json.Unmarshal(line, &ev) != nil || ev.Name == "" {
				continue
			}
			select {
			case events <- ev:
			default: // a full buffer already guarantees a capture
			}
		}
		werr := cmd.Wait()
		close(events)
		if ctx.Err() != nil {
			done <- nil
			return
		}
		done <- fmt.Errorf("rex watch exited: %v: %s", werr, strings.TrimSpace(stderr.String()))
	}()
	return events, done
}
