package snapshot

import (
	"bufio"
	"os"
	"testing"
	"time"

	"github.com/hagmonk/bront/internal/recovery/agent"
)

var t0 = time.Date(2026, 11, 6, 5, 48, 0, 0, time.UTC)

func entry(block, id string, pid int) Entry {
	return Entry{BlockID: block, SessionID: "session:s", PID: pid, Agent: agent.Session{Harness: "claude", ID: id, Cwd: "/src"}}
}

func TestReconcileGrace(t *testing.T) {
	const grace = 90 * time.Second
	s := Reconcile(Snapshot{}, "i1", t0, []Entry{entry("b1", "a", 1), entry("b2", "b", 2)}, grace)
	if len(s.Entries) != 2 || !s.Entries[0].FirstSeen.Equal(t0) {
		t.Fatalf("%+v", s)
	}
	// b2's agent exits (as at shutdown): kept, marked gone.
	s = Reconcile(s, "i1", t0.Add(10*time.Second), []Entry{entry("b1", "a", 1)}, grace)
	if len(s.Entries) != 2 || s.Entries[1].GoneSince == nil || !s.Entries[0].FirstSeen.Equal(t0) {
		t.Fatalf("after exit: %+v", s.Entries)
	}
	// Still gone inside the grace window: kept, GoneSince unchanged.
	s = Reconcile(s, "i1", t0.Add(60*time.Second), []Entry{entry("b1", "a", 1)}, grace)
	if len(s.Entries) != 2 || !s.Entries[1].GoneSince.Equal(t0.Add(10*time.Second)) {
		t.Fatalf("inside grace: %+v", s.Entries)
	}
	// Past the grace window: the operator quit it, so it drops out.
	s = Reconcile(s, "i1", t0.Add(101*time.Second), []Entry{entry("b1", "a", 1)}, grace)
	if len(s.Entries) != 1 || s.Entries[0].BlockID != "b1" {
		t.Fatalf("past grace: %+v", s.Entries)
	}
	// A new conversation in the same pane resets FirstSeen and GoneSince.
	s = Reconcile(s, "i1", t0.Add(2*time.Minute), []Entry{entry("b1", "z", 9)}, grace)
	if !s.Entries[0].FirstSeen.Equal(t0.Add(2*time.Minute)) || s.Entries[0].Agent.ID != "z" {
		t.Fatalf("replaced: %+v", s.Entries)
	}
	// Another instance's snapshot contributes nothing.
	s2 := Reconcile(s, "i2", t0.Add(3*time.Minute), nil, grace)
	if s2.ServerInstance != "i2" || len(s2.Entries) != 0 {
		t.Fatalf("instance change: %+v", s2)
	}
}

func TestAgyLosingLockDuringShutdown(t *testing.T) {
	e := entry("b", "old", 10)
	e.ProcStart, e.Agent.Harness = t0, "agy"
	prev := Reconcile(Snapshot{}, "i", t0, []Entry{e}, time.Minute)
	lost := e
	lost.Agent.ID, lost.Agent.Unresolved, lost.Agent.MissingLock = "", "no lock", true
	check := func(s Snapshot, at time.Duration, obs Entry, id string) Snapshot {
		t.Helper()
		next := Reconcile(s, "i", t0.Add(at), []Entry{obs}, time.Minute)
		if len(next.Entries) != 1 || next.Entries[0].Agent.ID != id {
			t.Fatalf("at %s: %+v", at, next.Entries)
		}
		return next
	}
	held := check(prev, time.Second, lost, "old")
	held = check(held, 30*time.Second, lost, "old")
	check(held, 61*time.Second, lost, "")
	changed := e
	changed.Agent.ID = "new"
	check(held, 31*time.Second, changed, "new")
	reused := lost
	reused.ProcStart = t0.Add(5 * time.Second)
	check(held, 31*time.Second, reused, "")
	lost.Agent.MissingLock = false
	check(held, 31*time.Second, lost, "")
}

func TestMatchingRequiresObservationAfterWrite(t *testing.T) {
	e := entry("b", "id", 1)

	led := NewLedger("i", "", Snapshot{Entries: []Entry{e}}, t0)
	led.Typed["b"] = Outcome{At: t0}
	s := Snapshot{ServerInstance: "i", Entries: []Entry{e}}
	if led.Matching(s) != 0 {
		t.Fatal("counted stale observation")
	}
	s.Entries[0].LastSeen = t0.Add(time.Second)
	if led.Matching(s) != 1 {
		t.Fatal("missed match")
	}
	s.Entries[0].GoneSince = &t0
	if led.Matching(s) != 0 {
		t.Fatal("gone pane")
	}
}

func TestStoreRetireAndMarker(t *testing.T) {
	st := Store{Dir: t.TempDir(), Keep: 2}
	if snap, err := st.Current(); err != nil || snap.ServerInstance != "" {
		t.Fatalf("empty store: %+v %v", snap, err)
	}
	// An empty snapshot is never retired.
	if err := st.Save(Snapshot{Version: Version, ServerInstance: "i0", UpdatedAt: t0}); err != nil {
		t.Fatal(err)
	}
	if _, p, err := st.Retire(); err != nil || p != "" {
		t.Fatalf("retired empty snapshot: %q %v", p, err)
	}
	for i, inst := range []string{"i1", "i2", "i3"} {
		snap := Snapshot{Version: Version, ServerInstance: inst, UpdatedAt: t0.Add(time.Duration(i) * time.Hour), Entries: []Entry{entry("b", "a", 1)}}
		if err := st.Save(snap); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.Retire(); err != nil {
			t.Fatal(err)
		}
	}
	latest, _, err := st.Latest()
	if err != nil || latest.ServerInstance != "i3" {
		t.Fatalf("latest = %+v, %v", latest, err)
	}
	if names, _ := st.generations(); len(names) != 2 {
		t.Errorf("kept %d generations, want 2", len(names))
	}
	if l, err := st.Ledger(); err != nil || l.ToInstance != "" {
		t.Fatalf("empty ledger: %+v %v", l, err)
	}
	l := NewLedger("i4", "gen", latest, t0)
	l.Typed["b"] = Outcome{At: t0, Command: "claude --resume a"}
	if err := st.SaveLedger(l); err != nil {
		t.Fatal(err)
	}
	got, err := st.Ledger()
	if err != nil || got.ToInstance != "i4" || !got.Settled("b") || got.Settled("other") || got.Pending == nil {
		t.Fatalf("ledger round trip: %+v %v", got, err)
	}
	for range 2 {
		if err := st.Journal(map[string]string{"k": "v"}); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(st.JournalPath())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	for sc := bufio.NewScanner(f); sc.Scan(); n++ {
	}
	if n != 2 {
		t.Errorf("journal lines = %d", n)
	}
}
