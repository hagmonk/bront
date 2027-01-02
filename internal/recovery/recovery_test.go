package recovery

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hagmonk/bront/internal/recovery/agent"
	"github.com/hagmonk/bront/internal/recovery/rexcli"
	"github.com/hagmonk/bront/internal/recovery/snapshot"
)

type fakeServer struct {
	state  rexcli.State
	writes []string
	err    error
}

func (f *fakeServer) Query(context.Context) (rexcli.State, error) { return f.state, nil }
func (f *fakeServer) Write(_ context.Context, _ string, _ rexcli.Pane, line string) error {
	f.writes = append(f.writes, line)
	return f.err
}
func (f *fakeServer) Watch(context.Context) (<-chan rexcli.Event, <-chan error) {
	panic("unexpected watch")
}

func fixture(t *testing.T) (recovery, *fakeServer, snapshot.Entry) {
	shell := &rexcli.Process{PID: 12, Cwd: "/src", Name: "bash"}
	p := rexcli.Pane{BlockID: "b", SessionID: "s", Process: &rexcli.ProcessState{Foreground: shell, Child: shell}}
	f := &fakeServer{state: rexcli.State{InstanceID: "new", Panes: []rexcli.Pane{p}}}
	d := recovery{resolver: resolver{client: f}, store: snapshot.Store{Dir: t.TempDir()}}
	e := snapshot.Entry{BlockID: "b", SessionID: "s", PaneCwd: "/src", Agent: agent.Session{Harness: "codex", ID: "chat"}}
	return d, f, e
}

func TestNativeBeforeInspect(t *testing.T) {
	d, f, e := fixture(t)
	p := &f.state.Panes[0]
	p.Native = true
	p.Agent = "pi"
	p.ID = "chat"
	got, ok, err := d.observe(*p)
	if err != nil || !ok || !got.Agent.Native || got.Agent.ID != "chat" {
		t.Fatalf("%+v %v", got, err)
	}
	if line, _, _ := (profiles{}).plan(e, f.state, nil); line != "" {
		t.Fatal("native owner displaced")
	}
	p.Native = false
	if line, _, _ := (profiles{}).plan(got, f.state, nil); line != "" {
		t.Fatal("old native owner displaced")
	}
	p.ResumeError = "unavailable"
	if line, _, _ := (profiles{}).plan(e, f.state, nil); line != "" {
		t.Fatal("unverified native owner displaced")
	}
}

func TestAllowlist(t *testing.T) {
	_, f, e := fixture(t)
	for k, want := range map[string]string{"pi": "pi --session chat", "codex": "codex resume chat", "agy": "agy --conversation chat", "claude": "claude --resume chat", "hermes": "hermes --resume chat"} {
		e.Agent.Harness = k
		if line, _, _ := (profiles{}).plan(e, f.state, nil); line != want {
			t.Fatalf("got %q for %s", line, k)
		}
	}
	for _, v := range []string{"chat\rwhoami", "--flag", "a b", "a&&b", "$(cmd)", "a/b", "a\x1b[3~"} {
		e.Agent.ID = v
		if line, _, _ := (profiles{}).plan(e, f.state, nil); line != "" {
			t.Fatalf("accepted %q", v)
		}
	}
	e.Agent.ID = "chat"
	if line, _, _ := (profiles{}).plan(e, f.state, map[string]bool{key(e.Agent): true}); line != "" {
		t.Fatal("duplicate accepted")
	}
	e.PaneCwd = "/elsewhere"
	if line, _, _ := (profiles{}).plan(e, f.state, nil); line != "" {
		t.Fatal("wrong cwd accepted")
	}
}

func TestDryRunCrashRecoveryAndUncertainWrite(t *testing.T) {
	d, f, e := fixture(t)
	ctx := t.Context()
	prev := snapshot.Snapshot{Version: 1, ServerInstance: "old", UpdatedAt: time.Now(), Entries: []snapshot.Entry{e}}
	if err := d.store.Save(prev); err != nil {
		t.Fatal(err)
	}
	if err := d.restore(ctx, f.state); err != nil || len(f.writes) > 0 {
		t.Fatalf("dry run: %v", err)
	}
	if _, err := d.capture(ctx, f.state); err != nil {
		t.Fatal(err)
	}
	d.apply = true
	f.err = errors.New("lost acknowledgement")
	if err := d.restore(ctx, f.state); err == nil {
		t.Fatal("lost acknowledgement not reported")
	}
	f.err = nil
	if err := d.restore(ctx, f.state); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 1 || f.writes[0] != "codex resume chat\r" {
		t.Fatalf("writes: %q", f.writes)
	}
}

func TestLateAndDeletedPanes(t *testing.T) {
	d, f, e := fixture(t)
	d.apply = true
	led := snapshot.NewLedger("new", "", snapshot.Snapshot{Entries: []snapshot.Entry{e}}, time.Now())
	late := rexcli.State{InstanceID: "new"}
	if next, err := d.progress(t.Context(), late, led); err != nil || next.IsZero() {
		t.Fatalf("late pane deadline %v %v", next, err)
	}
	if err := d.restore(t.Context(), f.state); err != nil || len(f.writes) != 1 {
		t.Fatalf("late pane %v", err)
	}
	led = snapshot.NewLedger("new", "", snapshot.Snapshot{Entries: []snapshot.Entry{e}}, time.Now().Add(-2*window))
	if next, err := d.progress(t.Context(), f.state, led); err != nil || !next.IsZero() || len(f.writes) != 1 {
		t.Fatalf("expired pane %v %v", next, err)
	}
}

func TestExclusiveWriter(t *testing.T) {
	d, _, _ := fixture(t)
	one, err := d.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	if two, err := d.lock(); err == nil {
		two.Close()
		t.Fatal("second writer acquired lock")
	}
}
