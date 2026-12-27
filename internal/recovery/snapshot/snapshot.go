// Package snapshot keeps the record of which agent conversation runs in which
// Rex pane, durably enough to survive the reboot that the record exists for.
package snapshot

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/hagmonk/bront/internal/recovery/agent"
)

// Version is the on-disk format.
const Version = 1

// Entry is one pane that holds an agent.
type Entry struct {
	BlockID   string `json:"block_id"`
	SessionID string `json:"session_id"`

	WindowID string `json:"window_id,omitempty"`

	// PaneCwd is the foreground process's directory, which Rex restores the
	// pane's new shell to.
	PaneCwd string        `json:"pane_cwd"`
	Agent   agent.Session `json:"agent"`

	PID       int       `json:"pid"`
	ProcStart time.Time `json:"proc_start"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	// GoneSince is set when the agent stopped being observed. Entries survive
	// a grace period so that agents dying moments before the server, as at
	// shutdown, are still restored; an agent the operator quit drops out.
	GoneSince *time.Time `json:"gone_since,omitempty"`
}

// Snapshot is the record for one Rex server instance.
type Snapshot struct {
	Version        int       `json:"version"`
	ServerInstance string    `json:"server_instance"`
	UpdatedAt      time.Time `json:"updated_at"`
	Entries        []Entry   `json:"entries"`
}

// Reconcile folds one observation of a server instance into prev. Observed
// holds every pane that currently runs an agent. A prev from another
// instance contributes nothing.
func Reconcile(prev Snapshot, instance string, now time.Time, observed []Entry, grace time.Duration) Snapshot {
	if prev.ServerInstance != instance {
		prev = Snapshot{}
	}
	old := make(map[string]Entry, len(prev.Entries))
	for _, e := range prev.Entries {
		old[e.BlockID] = e
	}
	next := Snapshot{Version: Version, ServerInstance: instance, UpdatedAt: now}
	seen := make(map[string]bool, len(observed))
	for _, e := range observed {
		// During shutdown, agy can release its presence lock before Rex
		// sees it exit. Keep the last known ID for the normal grace period
		// only for this exact process. A new lock supersedes it immediately.
		if o, ok := old[e.BlockID]; ok && e.Agent.Harness == "agy" && e.Agent.MissingLock &&
			o.Agent.Harness == "agy" && o.Agent.ID != "" && o.PID == e.PID &&
			!e.ProcStart.IsZero() && o.ProcStart.Equal(e.ProcStart) &&
			(o.GoneSince == nil || now.Sub(*o.GoneSince) < grace) {
			continue
		}
		seen[e.BlockID] = true
		e.LastSeen, e.GoneSince = now, nil
		if o, ok := old[e.BlockID]; ok && o.Agent.Harness == e.Agent.Harness && o.Agent.ID == e.Agent.ID && o.PID == e.PID {
			e.FirstSeen = o.FirstSeen
		} else {
			e.FirstSeen = now
		}
		next.Entries = append(next.Entries, e)
	}
	for _, o := range prev.Entries {
		if seen[o.BlockID] {
			continue
		}
		if o.GoneSince == nil {
			t := now
			o.GoneSince = &t
		}
		if now.Sub(*o.GoneSince) < grace {
			next.Entries = append(next.Entries, o)
		}
	}
	slices.SortFunc(next.Entries, func(a, b Entry) int { return cmp.Compare(a.BlockID, b.BlockID) })
	return next
}

// Store is the state directory.
type Store struct {
	Dir string
	// Keep bounds retained generations.
	Keep int
}

func (s Store) path(name string) string { return filepath.Join(s.Dir, name) }

// Current is the snapshot of the server being watched.
func (s Store) Current() (Snapshot, error) { return s.load(s.path("snapshot.json")) }

// Load reads a snapshot file; a missing file is an empty snapshot.
func Load(path string) (Snapshot, error) { return Store{}.load(path) }

func (s Store) load(path string) (Snapshot, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Snapshot{}, nil
	}
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("%s: %w", path, err)
	}
	if snap.Version != Version {
		return Snapshot{}, fmt.Errorf("%s: format version %d, want %d", path, snap.Version, Version)
	}
	return snap, nil
}

// Save replaces the current snapshot atomically.
func (s Store) Save(snap Snapshot) error {
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return s.writeAtomic("snapshot.json", append(b, '\n'))
}

// Retire moves the current snapshot into generations/ when it records any
// agent, so the record of the server that went away is kept for restore and
// inspection, and returns it. A snapshot with no entries is left to be
// replaced: it must never displace a generation that has some.
func (s Store) Retire() (Snapshot, string, error) {
	snap, err := s.Current()
	if err != nil || len(snap.Entries) == 0 {
		return snap, "", err
	}
	dir := s.path("generations")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return snap, "", err
	}
	name := fmt.Sprintf("%s-%x.json", snap.UpdatedAt.UTC().Format("20060102T150405.000000000Z"), sha256.Sum256([]byte(snap.ServerInstance)))
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return snap, "", err
	}
	if err := s.writeAtomic(filepath.Join("generations", name), append(b, '\n')); err != nil {
		return snap, "", err
	}
	s.prune(dir)
	return snap, filepath.Join(dir, name), nil
}

// Latest returns the newest retired generation and its path.
func (s Store) Latest() (Snapshot, string, error) {
	names, err := s.generations()
	if err != nil || len(names) == 0 {
		return Snapshot{}, "", err
	}
	p := filepath.Join(s.path("generations"), names[len(names)-1])
	snap, err := s.load(p)
	return snap, p, err
}

func (s Store) generations() ([]string, error) {
	ents, err := os.ReadDir(s.path("generations"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names) // names start with a UTC timestamp
	return names, nil
}

func (s Store) prune(dir string) {
	keep := cmp.Or(s.Keep, 20)
	names, err := s.generations()
	if err != nil {
		return
	}
	for len(names) > keep {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

// Ledger tracks one restore per pane, so that a pane is typed into at most
// once and a pane that was not ready is retried rather than forgotten.
type Ledger struct {
	Version    int       `json:"version"`
	ToInstance string    `json:"to_instance"`
	Generation string    `json:"generation,omitempty"`
	Started    time.Time `json:"started"`
	Attempts   int       `json:"attempts"`
	// Snapshot is the server that went away, copied so the ledger stands alone.
	Snapshot Snapshot `json:"snapshot"`
	// Typed is recorded immediately before typing: a crash between the record
	// and the keystrokes loses one pane's resume, never doubles it.
	Typed map[string]Outcome `json:"typed,omitempty"`
	// Pending holds panes that may still become ready, with the latest reason.
	Pending map[string]Outcome `json:"pending,omitempty"`
	// Abandoned holds panes that will not be restored, and why.
	Abandoned map[string]Outcome `json:"abandoned,omitempty"`
	Done      bool               `json:"done"`
}

// Outcome is one pane's state in a ledger.
type Outcome struct {
	At      time.Time `json:"at"`
	Command string    `json:"command,omitempty"`
	Reason  string    `json:"reason,omitempty"`
}

// NewLedger starts a restore of snap into instance.
func NewLedger(instance, generation string, snap Snapshot, now time.Time) Ledger {
	return Ledger{Version: Version, ToInstance: instance, Generation: generation, Started: now, Snapshot: snap,
		Typed: map[string]Outcome{}, Pending: map[string]Outcome{}, Abandoned: map[string]Outcome{}}
}

// Settled reports whether block needs no further attempt.
func (l Ledger) Settled(block string) bool {
	_, typed := l.Typed[block]
	_, gone := l.Abandoned[block]
	return typed || gone
}

// Matching counts typed commands whose conversation is actually visible in
// the latest capture. A later conversation switch or exit changes this count.
func (l Ledger) Matching(cur Snapshot) int {
	if cur.ServerInstance != l.ToInstance {
		return 0
	}
	live := make(map[string]agent.Session)
	for _, e := range cur.Entries {
		if typed, ok := l.Typed[e.BlockID]; ok && e.GoneSince == nil && e.Agent.Restorable() && !e.LastSeen.Before(typed.At) {
			live[e.BlockID] = e.Agent
		}
	}
	n := 0
	for _, e := range l.Snapshot.Entries {
		s, ok := live[e.BlockID]
		if ok && s.Harness == e.Agent.Harness && s.ID == e.Agent.ID && s.Fresh == e.Agent.Fresh {
			n++
		}
	}
	return n
}

// Ledger reads the restore ledger; a missing file is the zero ledger.
func (s Store) Ledger() (Ledger, error) {
	b, err := os.ReadFile(s.path("restore.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Ledger{}, nil
	}
	if err != nil {
		return Ledger{}, err
	}
	var l Ledger
	if err := json.Unmarshal(b, &l); err != nil {
		return Ledger{}, fmt.Errorf("restore.json: %w", err)
	}
	if l.Version != Version {
		return Ledger{}, fmt.Errorf("restore.json: invalid version %d", l.Version)
	}
	for _, m := range []*map[string]Outcome{&l.Typed, &l.Pending, &l.Abandoned} {
		if *m == nil {
			*m = map[string]Outcome{}
		}
	}
	return l, nil
}

// SaveLedger replaces the ledger atomically.
func (s Store) SaveLedger(l Ledger) error {
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return s.writeAtomic("restore.json", append(b, '\n'))
}

// Journal appends one JSON record to journal.jsonl.
func (s Store) Journal(rec any) error {
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(s.path("journal.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// JournalPath is where Journal writes.
func (s Store) JournalPath() string { return s.path("journal.jsonl") }

func (s Store) writeAtomic(rel string, b []byte) error {
	dst := s.path(rel)
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
