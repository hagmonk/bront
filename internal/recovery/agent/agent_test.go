package agent

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"testing"
	"time"

	"github.com/hagmonk/bront/internal/recovery/proc"
	"github.com/hagmonk/bront/internal/recovery/rexcli"
)

var t0 = time.Date(2026, 11, 6, 6, 0, 0, 0, time.UTC)

func pane(fgName, cwd, title string, pid int) rexcli.Pane {
	return rexcli.Pane{
		BlockID: "block:x",
		Process: &rexcli.ProcessState{
			Child:      &rexcli.Process{PID: 1},
			Ancestors:  []rexcli.Process{{PID: 2}, {PID: 1}},
			Foreground: &rexcli.Process{PID: pid, Name: fgName, Cwd: cwd},
		},
		Title: &rexcli.Title{Title: title},
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func claudeFixture(t *testing.T) (home, acct string) {
	home = t.TempDir()
	acct = filepath.Join(home, ".claude")
	cwd := "/src"
	writeFile(t, filepath.Join(acct, "sessions", "4242.json"), fmt.Sprintf(
		`{"pid":4242,"sessionId":"aaaa-1","cwd":%q,"startedAt":%d,"kind":"interactive"}`, cwd, t0.Add(time.Second).UnixMilli()))
	writeFile(t, filepath.Join(acct, "projects", "-src", "aaaa-1.jsonl"), "{}\n")
	// An empty session: registered but never prompted, so no transcript.
	writeFile(t, filepath.Join(acct, "sessions", "5151.json"), fmt.Sprintf(
		`{"pid":5151,"sessionId":"bbbb-2","cwd":%q,"startedAt":%d}`, cwd, t0.UnixMilli()))
	// A stale registry from a process that held pid 6060 before this boot.
	writeFile(t, filepath.Join(home, ".claude", "sessions", "6060.json"), fmt.Sprintf(
		`{"pid":6060,"sessionId":"cccc-3","cwd":%q,"startedAt":%d}`, cwd, t0.Add(-30*24*time.Hour).UnixMilli()))
	return home, acct
}

func TestClaudeDetect(t *testing.T) {
	home, acct := claudeFixture(t)
	c := Claude{Home: home}
	cwd := "/src"

	o := Observation{Pane: pane("2.1.319", cwd, "", 4242), Proc: proc.Info{PID: 4242, Start: t0,
		Argv: []string{"/bin/claude", "--resume", "old-id", "--model", "opus", "fix it"},
		Env:  map[string]string{"CLAUDE_CONFIG_DIR": acct}}}
	s, ok, err := Identify([]Detector{c}, o)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if s.ID != "aaaa-1" {
		t.Fatalf("unexpected session: %+v", s)
	}
	o2 := Observation{Pane: pane("2.1.319", cwd, "", 5151), Proc: proc.Info{PID: 5151, Start: t0, Argv: []string{"claude"}}}
	s2, ok, _ := c.Detect(o2)
	if !ok || !s2.Fresh || s2.ID != "" || !s2.Restorable() {
		t.Errorf("empty session: %+v ok=%v", s2, ok)
	}
	// Stale pid reuse is not this process's session.
	o3 := Observation{Pane: pane("bash", cwd, "", 6060), Proc: proc.Info{PID: 6060, Start: t0, Argv: []string{"-bash"}}}
	if _, ok, _ := c.Detect(o3); ok {
		t.Error("stale registry matched a reused pid")
	}

	// A claude binary with no registry is reported, not guessed.
	o4 := Observation{Pane: pane("2.1.319", cwd, "", 7070), Proc: proc.Info{PID: 7070, Start: t0, Argv: []string{"claude"}}}
	s4, ok, _ := c.Detect(o4)
	if !ok || s4.Restorable() || s4.Unresolved == "" {
		t.Errorf("unregistered claude: %+v", s4)
	}
}

func codexDB(t *testing.T, home string, rows ...codexThread) {
	t.Helper()
	path := filepath.Join(home, ".codex", "state_5.sqlite")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// An older schema generation must be ignored.
	writeFile(t, filepath.Join(home, ".codex", "state_4.sqlite"), "")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE threads (id TEXT PRIMARY KEY, cwd TEXT, source TEXT, archived INTEGER,
		name TEXT, created_at INTEGER, updated_at INTEGER, created_at_ms INTEGER, updated_at_ms INTEGER, rollout_path TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		source := `"cli"`
		if r.Name == "subagent" {
			source = `{"subagent":{"thread_spawn":{}}}`
		}
		if _, err := db.Exec(`INSERT INTO threads VALUES (?,?,?,0,?,?,?,?,?,?)`, r.ID, "/src", source, r.Name,
			r.CreatedMS/1000, r.UpdatedMS/1000, r.CreatedMS, r.UpdatedMS, r.Rollout); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCodexDetect(t *testing.T) {
	home := t.TempDir()
	ms := func(d time.Duration) int64 { return t0.Add(d).UnixMilli() }
	codexDB(t, home,
		codexThread{ID: "old", Name: "Original task", CreatedMS: ms(-48 * time.Hour), UpdatedMS: ms(time.Minute)},
		codexThread{ID: "new", Name: "Another task", CreatedMS: ms(10 * time.Second), UpdatedMS: ms(2 * time.Minute)},
		codexThread{ID: "kid", Name: "subagent", CreatedMS: ms(20 * time.Second), UpdatedMS: ms(3 * time.Minute)},
	)
	c := Codex{Home: home}
	start := t0

	// Title names the thread even though argv resumed a different one.
	o := Observation{Pane: pane("codex", "/src", "⠏ Another task", 9),
		Proc: proc.Info{PID: 9, Start: start, Argv: []string{"codex", "resume", "33333333-3333-3333-3333-333333333333"}}}
	s, ok, err := c.Detect(o)
	if err != nil || !ok || s.ID != "new" {
		t.Fatalf("s=%+v ok=%v err=%v", s, ok, err)
	}
	// No title match: argv wins.
	o.Pane.Title.Title = "Something else"
	if s, _, _ := c.Detect(o); s.ID != "33333333-3333-3333-3333-333333333333" {
		t.Errorf("argv thread not used: %+v", s)
	}

	// Fresh TUI, untitled: the one thread created since start (subagents excluded).
	o2 := Observation{Pane: pane("codex", "/src", "codex", 10), Proc: proc.Info{PID: 10, Start: start, Argv: []string{"codex"}}}
	if s, _, _ := c.Detect(o2); s.ID != "new" {
		t.Errorf("created-since-start not chosen: %+v", s)
	}

	// Fresh TUI started after every thread: nothing to resume, restart empty.
	o3 := Observation{Pane: pane("codex", "/src", "", 11), Proc: proc.Info{PID: 11, Start: t0.Add(time.Hour), Argv: []string{"codex"}}}
	if s, _, _ := c.Detect(o3); !s.Fresh || s.ID != "" {
		t.Errorf("expected fresh: %+v", s)
	}

	// Non-interactive subcommands are not agents to restore.
	o4 := Observation{Pane: pane("codex", "/src", "", 12), Proc: proc.Info{PID: 12, Start: start, Argv: []string{"codex", "exec", "x"}}}
	if _, ok, _ := c.Detect(o4); ok {
		t.Error("codex exec detected as an interactive thread")
	}
}

func TestPickCodexThreadAmbiguous(t *testing.T) {
	threads := []codexThread{{ID: "a", CreatedMS: 100, UpdatedMS: 100}, {ID: "b", CreatedMS: 200, UpdatedMS: 200}}
	id, fresh, why := pickCodexThread(threads, "", "", 50)
	if id != "" || fresh || why == "" {
		t.Errorf("id=%q fresh=%v why=%q", id, fresh, why)
	}
}

type fakeProcs map[int]proc.Info

func (f fakeProcs) Inspect(pid int) (proc.Info, error) {
	if i, ok := f[pid]; ok {
		return i, nil
	}
	return proc.Info{}, os.ErrNotExist
}

func TestHermesDetect(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".hermes", "runtime", "active_sessions.json"), fmt.Sprintf(
		`{"entries":[{"pid":31,"session_id":"20261106_hermes","process_start_time":%f}]}`, float64(t0.UnixMilli())/1000))
	procs := fakeProcs{
		30: {PID: 30, PPID: 2, Start: t0, Argv: []string{"/bin/sh", "/bin/hermes"}},
		31: {PID: 31, PPID: 30, Start: t0, Argv: []string{"python3", "-m", "hermes", "-m", "glm"}},
	}
	h := Hermes{Home: home, Inspector: procs}
	o := Observation{Pane: pane("hermes", "/src", "", 30), Proc: procs[30]}
	s, ok, err := h.Detect(o)
	if err != nil || !ok || s.ID != "20261106_hermes" {
		t.Fatalf("s=%+v ok=%v err=%v", s, ok, err)
	}
	// A lease for an unrelated process tree does not match.
	o2 := Observation{Pane: pane("bash", "/src", "", 99), Proc: proc.Info{PID: 99, Start: t0}}
	if _, ok, _ := h.Detect(o2); ok {
		t.Error("matched an unrelated pane")
	}
}

func TestNormalizeTitle(t *testing.T) {
	for in, want := range map[string]string{
		"⠏ Investigate example": "Investigate example",
		"✳ Review plan":         "Review plan",
		"Review example":        "Review example",
		"  ":                    "",
	} {
		if got := NormalizeTitle(in); got != want {
			t.Errorf("NormalizeTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCodexIndexReusesHandleOnlyWithinHome(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	codexDB(t, a, codexThread{ID: "first", UpdatedMS: 1001}, codexThread{ID: "second", UpdatedMS: 999}, codexThread{ID: "other", Name: "subagent", UpdatedMS: 5000})
	codexDB(t, b, codexThread{ID: "isolated", UpdatedMS: 2000})
	var idx CodexIndex
	defer idx.Close()
	path := func(home string) string { return filepath.Join(home, ".codex", "state_5.sqlite") }
	check := func(home, explicit, want string) {
		t.Helper()
		got, err := idx.candidates(path(home), "/src", 1001, explicit)
		if err != nil || len(got) != 1 || got[0].ID != want {
			t.Fatalf("candidates: %+v, err %v, want %s", got, err, want)
		}
	}
	check(a, "first", "first") // same thread via both paths
	before := idx.db
	db, err := sql.Open("sqlite", path(a))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE threads SET archived=1 WHERE id='first';
 UPDATE threads SET updated_at_ms=NULL, updated_at=2 WHERE id='second'`); err != nil {
		t.Fatal(err)
	}
	check(a, "", "second")
	if idx.db != before {
		t.Fatal("reopened unchanged index")
	}
	check(b, "", "isolated")
	if err := before.Ping(); err == nil {
		t.Fatal("previous index still open")
	}
	got, err := idx.candidates(path(a), "/elsewhere", 3000, "second")
	if err != nil || len(got) != 1 || got[0].ID != "second" {
		t.Fatalf("explicit resume: %+v %v", got, err)
	}
}
