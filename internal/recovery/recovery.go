package recovery

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hagmonk/bront/internal/recovery/agent"
	"github.com/hagmonk/bront/internal/recovery/rexcli"
	"github.com/hagmonk/bront/internal/recovery/snapshot"
)

const (
	grace  = 90 * time.Second
	window = 5 * time.Minute
)

type recovery struct {
	resolver
	store snapshot.Store
	apply bool
}

// Run accepts identify or recover as its first argument.
func Run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("expected identify or recover")
	}
	op := args[0]
	args = args[1:]
	if op == "recover" {
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
			fmt.Println("bront recover audit               List native, fallback and unresolved panes")
			fmt.Println("bront recover snapshot            Save a one-time capture")
			fmt.Println("bront recover daemon [--apply]    Watch Rex, plan or apply on restart")
			fmt.Println("bront recover restore [--apply]   Plan or apply the previous capture")
			fmt.Println("Unix opt-ins for capture and restore: --claude-profiles and --preserve-agy-permissions")
			fmt.Println("Use --state-dir DIR with snapshot, daemon or restore. Only --apply sends terminal input.")
			return nil
		}
		op = "audit"
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			op = args[0]
			args = args[1:]
		}
	} else if op != "identify" {
		return fmt.Errorf("unknown command %q", op)
	}
	fs := flag.NewFlagSet("bront "+op, flag.ContinueOnError)
	var session, block, dir string
	var apply bool
	var options profiles
	switch op {
	case "identify":
		fs.StringVar(&session, "session", "", "full session ID")
		fs.StringVar(&block, "block", "", "full terminal block ID")
	case "audit", "snapshot", "daemon", "restore":
		if op != "audit" {
			if runtime.GOOS != "windows" {
				fs.BoolVar(&options.claude, "claude-profiles", false, "retain numeric CLAUDE_ACCOUNT, model and effort")
				fs.BoolVar(&options.agy, "preserve-agy-permissions", false, "retain an explicit leading agy permission bypass on trusted panes")
			}
			fs.StringVar(&dir, "state-dir", "", "private recovery state directory")
		}
		if op == "restore" || op == "daemon" {
			fs.BoolVar(&apply, "apply", false, "send fallback commands to restored shells")
		}
	default:
		return errors.New("usage: bront recover [audit|snapshot|daemon|restore]")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if op == "identify" {
		id, err := Identify(ctx, session, block)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(id)
	}
	r, err := newResolver()
	if err != nil {
		return err
	}
	if op == "audit" {
		st, err := r.client.Query(ctx)
		if err != nil {
			return err
		}
		entries, err := r.observeAll(ctx, st)
		for _, e := range entries {
			status := "fallback"
			switch {
			case e.Agent.Native:
				status = "native"
			case !e.Agent.Restorable():
				status = "unresolved"
			}
			fmt.Printf("%s\t%s\t%s\t%s\n", e.BlockID, e.Agent.Harness, status, e.Agent.Unresolved)
		}
		return err
	}
	if dir == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		if runtime.GOOS == "linux" {
			root = os.Getenv("XDG_STATE_HOME")
			if root == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				root = filepath.Join(home, ".local", "state")
			}
		}
		dir = filepath.Join(root, "bront", "recovery")
	}
	r.profiles = options
	d := recovery{resolver: r, store: snapshot.Store{Dir: dir}, apply: apply}
	if op != "restore" || apply {
		lock, err := d.lock()
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	if op == "daemon" {
		return d.watch(ctx)
	}
	st, err := r.client.Query(ctx)
	if err != nil {
		return err
	}
	if op == "restore" {
		return d.restore(ctx, st)
	}
	_, err = d.capture(ctx, st)
	return err
}

func (d recovery) lock() (*os.File, error) {
	if err := os.MkdirAll(d.store.Dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(d.store.Dir, "writer.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot acquire recovery writer lock: %w", err)
	}
	return f, nil
}

// capture preserves a pending restore before replacing the previous generation.
// Old snapshots survive interruption at each step.
func (d recovery) capture(ctx context.Context, st rexcli.State) (time.Time, error) {
	var next time.Time
	current, err := d.store.Current()
	if err != nil {
		return next, err
	}
	if current.ServerInstance != "" && current.ServerInstance != st.InstanceID && len(current.Entries) > 0 {
		prev, name, err := d.store.Retire()
		if err != nil {
			return next, err
		}
		old, err := d.store.Ledger()
		if err != nil {
			return next, err
		}
		if old.ToInstance != st.InstanceID {
			if err = d.store.SaveLedger(snapshot.NewLedger(st.InstanceID, name, prev, time.Now())); err != nil {
				return next, err
			}
		}
	}
	observed, err := d.observeAll(ctx, st)
	if ctx.Err() != nil {
		return next, ctx.Err()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bront: incomplete inspection:", err)
	}
	snap := snapshot.Reconcile(current, st.InstanceID, time.Now(), observed, grace)
	for _, e := range snap.Entries {
		if e.GoneSince != nil {
			expires := e.GoneSince.Add(grace)
			if next.IsZero() || expires.Before(next) {
				next = expires
			}
		}
	}
	return next, d.store.Save(snap)
}

// plan validates the executable, conversation ID and optional profile fields
// before rendering the fallback command.
func (opts profiles) plan(e snapshot.Entry, st rexcli.State, duplicates map[string]bool) (line, reason string, retry bool) {
	a := e.Agent
	if a.Native {
		return "", "owned by Rex", false
	}
	if !a.Restorable() {
		return "", "unresolved", false
	}
	if a.ID != "" && duplicates[key(a)] {
		return "", "conversation already running or duplicated", false
	}
	p, ok := st.Pane(e.BlockID)
	if !ok {
		return "", "pane absent", true
	}
	if p.Native || p.ResumeError != "" {
		return "", "native recovery active or unverifiable", false
	}
	if p.SessionID != e.SessionID {
		return "", "pane changed session", false
	}
	if !p.AtShell() {
		if fg := p.Foreground(); fg != nil && fg.Name != "login" {
			return "", "pane occupied", false
		}
		return "", "shell unavailable", true
	}
	if e.PaneCwd == "" || p.Foreground().Cwd != e.PaneCwd {
		return "", "working directory changed", false
	}
	verbs := map[string]string{"claude": "--resume", "codex": "resume", "agy": "--conversation", "pi": "--session", "hermes": "--resume"}
	verb, ok := verbs[a.Harness]
	if !ok {
		return "", "unknown agent", false
	}
	if a.Fresh && a.ID == "" && (a.Harness == "claude" || a.Harness == "codex") {
		return opts.launch(a), "", false
	}
	if !safeID.MatchString(a.ID) {
		return "", "invalid conversation ID", false
	}
	line = opts.launch(a)
	if a.Harness == "agy" && a.Sandbox {
		line += " --sandbox"
	}
	return line + " " + verb + " " + a.ID, "", false
}

func key(a agent.Session) string { return a.Harness + "\x00" + a.ID }

func (d recovery) restore(ctx context.Context, st rexcli.State) error {
	ledger, err := d.store.Ledger()
	if err != nil {
		return err
	}
	if ledger.ToInstance != st.InstanceID {
		cur, err := d.store.Current()
		if err != nil {
			return err
		}
		if cur.ServerInstance == "" || cur.ServerInstance == st.InstanceID || len(cur.Entries) == 0 {
			return errors.New("no previous snapshot for this server restart")
		}
		ledger = snapshot.NewLedger(st.InstanceID, "", cur, time.Now())
	}
	_, err = d.progress(ctx, st, ledger)
	return err
}

func (d recovery) progress(ctx context.Context, st rexcli.State, led snapshot.Ledger) (time.Time, error) {
	var next time.Time
	if led.ToInstance != st.InstanceID || led.Done {
		return next, nil
	}
	active, err := d.observeAll(ctx, st)
	if err != nil {
		return next, fmt.Errorf("cannot verify existing conversations: %w", err)
	}
	seen, duplicates := map[string]bool{}, map[string]bool{}
	for _, e := range active {
		duplicates[key(e.Agent)] = true
	}
	for _, e := range led.Snapshot.Entries {
		k := key(e.Agent)
		if seen[k] {
			duplicates[k] = true
		}
		seen[k] = true
	}
	led.Attempts++
	deadline := led.Started.Add(window)
	for _, e := range led.Snapshot.Entries {
		b := e.BlockID
		if led.Settled(b) {
			continue
		}
		line, reason, retry := d.profiles.plan(e, st, duplicates)
		now := time.Now()
		if !now.Before(deadline) {
			line, reason, retry = "", "restore deadline elapsed", false
		}
		if !d.apply {
			if reason == "" {
				reason = "would resume"
			}
			fmt.Printf("%s\t%s\t%s\n", b, e.Agent.Harness, reason)
			continue
		}
		delete(led.Pending, b)
		if retry {
			led.Pending[b] = snapshot.Outcome{At: now, Reason: reason}
			next = deadline
			continue
		}
		if reason == "" {
			// Recheck the exact server, pane, foreground shell and native owner.
			check, err := d.client.Query(ctx)
			if err != nil {
				return next, err
			}
			if check.InstanceID != st.InstanceID {
				return next, errors.New("server changed during recovery")
			}
			confirm, why, _ := d.profiles.plan(e, check, duplicates)
			before, _ := st.Pane(b)
			after, _ := check.Pane(b)
			if confirm != line || before.Foreground().PID != after.Foreground().PID {
				reason = "pane changed before dispatch: " + why
			}
		}
		if reason != "" {
			led.Abandoned[b] = snapshot.Outcome{At: now, Reason: reason}
		} else {
			// An ambiguous write must never be retried automatically.
			led.Typed[b] = snapshot.Outcome{At: now, Command: line}
			if err := d.store.SaveLedger(led); err != nil {
				return next, err
			}
			shell, _ := st.Pane(b)
			if err := d.client.Write(ctx, st.InstanceID, shell, line+"\r"); err != nil {
				return next, fmt.Errorf("delivery uncertain for %s, will not retry: %w", b, err)
			}
			reason = "dispatched"
		}
		if err := d.store.Journal(map[string]string{"block": b, "agent": e.Agent.Harness, "outcome": reason, "time": now.UTC().Format(time.RFC3339Nano)}); err != nil {
			return next, err
		}
	}
	if !d.apply {
		return next, nil
	}
	led.Done = len(led.Pending) == 0
	return next, d.store.SaveLedger(led)
}
