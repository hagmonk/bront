package agent

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
	_ "modernc.org/sqlite" // Codex's thread index is SQLite
)

// Codex recognizes the Codex TUI. Its thread is named on the command line
// only after `codex resume ID`; a fresh TUI hands its thread to the shared
// app-server, so the thread is then found in Codex's state database: a
// top-level thread in the TUI's directory whose name is the pane title, or
// the only one created since the TUI started. Anything less certain is
// reported, not guessed.
type Codex struct {
	Home string
}

// codexValued are Codex flags that take a value, so their value is not
// mistaken for the subcommand or session id.
var codexValued = set("-c", "--config", "-m", "--model", "-p", "--profile", "-C", "--cd",
	"-s", "--sandbox", "-a", "--ask-for-approval", "-i", "--image", "--enable", "--disable",
	"--add-dir", "--local-provider", "--remote", "--remote-auth-token-env")

var codexSubcommands = set("exec", "e", "review", "login", "logout", "mcp", "mcp-server",
	"app-server", "app", "completion", "sandbox", "debug", "apply", "a", "cloud", "features",
	"agents", "remote-control", "plugin", "help")

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type codexArgs struct {
	sub    string // "", "resume", "fork"
	cd     string
	thread string // a UUID given to resume
}

func parseCodexArgs(argv []string) codexArgs {
	var a codexArgs
	for i := 1; i < len(argv); i++ {
		t := argv[i]
		if t == "--" {
			break
		}
		name, val, hasEq := strings.Cut(t, "=")
		if codexValued[t] && i+1 < len(argv) {
			if t == "-C" || t == "--cd" {
				a.cd = argv[i+1]
			}
			i++
			continue
		}
		if hasEq && codexValued[name] {
			if name == "--cd" {
				a.cd = val
			}
			continue
		}
		if strings.HasPrefix(t, "-") {
			continue
		}
		switch {
		case a.sub == "" && (t == "resume" || t == "fork" || codexSubcommands[t]):
			a.sub = t
		case (a.sub == "resume" || a.sub == "fork") && a.thread == "" && uuidRe.MatchString(t):
			a.thread = t
		}
	}
	return a
}

// Harness implements Detector.
func (Codex) Harness() string { return "codex" }

func isCodex(o Observation) bool {
	if fg := o.Pane.Foreground(); fg != nil && (base(fg.Name) == "codex" || base(fg.Path) == "codex") {
		return true
	}
	return len(o.Proc.Argv) > 0 && base(o.Proc.Argv[0]) == "codex"
}

// Detect implements Detector.
func (c Codex) Detect(o Observation) (Session, bool, error) {
	if !isCodex(o) {
		return Session{}, false, nil
	}
	a := parseCodexArgs(o.Proc.Argv)
	if a.sub != "" && a.sub != "resume" && a.sub != "fork" {
		return Session{}, false, nil // exec, review, app-server, …: not an interactive thread
	}
	cwd := a.cd
	if cwd == "" {
		cwd = o.Cwd()
	} else if !filepath.IsAbs(cwd) {
		cwd = filepath.Join(o.Cwd(), cwd)
	}
	s := Session{Cwd: cwd}
	// A fork's positional ID is the parent. Never fall back to resuming it.
	var parent string
	if a.sub == "fork" {
		parent, a.thread = a.thread, ""
	}
	db, err := c.stateDB(o.Proc.Env)
	if err != nil {
		if a.thread != "" {
			s.ID = a.thread
			return s, true, nil
		}
		return Session{}, false, err
	}
	threads, err := o.CodexIndex.candidates(db, cwd, o.Proc.Start.UnixMilli()-2000, a.thread)
	if err != nil {
		if a.thread != "" {
			s.ID = a.thread
			return s, true, nil
		}
		return Session{}, false, err
	}
	title := codexTitle(o.Pane.TitleText())
	if a.sub == "fork" {
		s.ID, s.Unresolved = pickCodexFork(threads, parent, title, o.Proc.Start.UnixMilli())
		return s, true, nil
	}
	id, fresh, why := pickCodexThread(threads, a.thread, title, o.Proc.Start.UnixMilli()-2000)
	switch {
	case id != "":
		s.ID, s.Unresolved = id, ""
	case fresh && s.Unresolved == "":
		s.Fresh = true
	default:
		if s.Unresolved == "" {
			s.Unresolved = why
		}
	}
	return s, true, nil
}

type codexThread struct {
	ID        string
	Name      string
	Rollout   string
	CreatedMS int64
	UpdatedMS int64
}

func codexTitle(title string) string {
	return strings.TrimPrefix(NormalizeTitle(title), "Action Required | ")
}

// A shared app-server owns the rollout files. The session_meta record at
// the start of each rollout identifies the child and the original thread.
// Older rollouts may have been compressed since the SQLite row was written.
func (t codexThread) parent() (string, bool) {
	f, err := os.Open(t.Rollout)
	compressed := strings.HasSuffix(t.Rollout, ".zst")
	if errors.Is(err, os.ErrNotExist) && !compressed {
		f, err = os.Open(t.Rollout + ".zst")
		compressed = true
	}
	if err != nil {
		return "", false
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	if compressed {
		z, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1))
		if err != nil {
			return "", false
		}
		defer z.Close()
		dec = json.NewDecoder(z)
	}
	var meta struct {
		Type    string `json:"type"`
		Payload struct {
			ID     string `json:"id"`
			Parent string `json:"forked_from_id"`
		} `json:"payload"`
	}
	if dec.Decode(&meta) != nil || meta.Type != "session_meta" || meta.Payload.ID != t.ID {
		return "", false
	}
	return meta.Payload.Parent, true
}

func pickCodexFork(threads []codexThread, parent, title string, startMS int64) (string, string) {
	var child string
	for _, t := range threads {
		if t.CreatedMS < startMS || t.ID == parent || title == "" || (title != t.ID && title != NormalizeTitle(t.Name)) {
			continue
		}
		from, ok := t.parent()
		if !ok {
			return "", "cannot verify Codex fork metadata"
		}
		if from == "" || (parent != "" && from != parent) {
			continue
		}
		if child != "" {
			return "", "multiple Codex forks match this title and parent"
		}
		child = t.ID
	}
	if child == "" {
		return "", "no matching Codex fork with verified parent metadata"
	}
	return child, ""
}

// For an original pane and its same-named forks, every child must point
// directly to the same original. Never choose by most recent activity.
func codexOriginal(named []codexThread, sinceMS int64) string {
	var root string
	parents := make(map[string]string)
	for _, t := range named {
		from, ok := t.parent()
		if !ok || t.CreatedMS < sinceMS {
			return ""
		}
		if from == "" {
			if root != "" {
				return ""
			}
			root = t.ID
		}
		parents[t.ID] = from
	}
	for id, parent := range parents {
		if id != root && parent != root {
			return ""
		}
	}
	return root
}

// pickCodexThread chooses, in order: the one thread whose name is the pane
// title; the thread named on the command line; the one thread created since
// the TUI started; the one thread written since it started. No thread at all
// means a TUI that never started one.
func pickCodexThread(threads []codexThread, argvThread, title string, sinceMS int64) (id string, fresh bool, why string) {
	if title != "" {
		var named []codexThread
		for _, t := range threads {
			if uuidRe.MatchString(title) && title == t.ID {
				return t.ID, false, ""
			}
			if t.Name != "" && NormalizeTitle(t.Name) == title {
				named = append(named, t)
			}
		}
		if len(named) == 1 {
			return named[0].ID, false, ""
		}
		if len(named) > 1 && argvThread == "" {
			if root := codexOriginal(named, sinceMS); root != "" {
				return root, false, ""
			}
			return "", false, "multiple same-named Codex threads without a unique original"
		}
	}
	if argvThread != "" {
		return argvThread, false, ""
	}
	var created, updated []string
	for _, t := range threads {
		if t.CreatedMS >= sinceMS {
			created = append(created, t.ID)
		}
		if t.UpdatedMS >= sinceMS {
			updated = append(updated, t.ID)
		}
	}
	switch {
	case len(created) == 1:
		return created[0], false, ""
	case len(created) == 0 && len(updated) == 1:
		return updated[0], false, ""
	case len(created) == 0 && len(updated) == 0:
		return "", true, ""
	}
	return "", false, fmt.Sprintf("%d Codex threads in this directory changed since the TUI started and none matches the title", len(updated))
}

func (c Codex) stateDB(env map[string]string) (string, error) {
	home := env["CODEX_HOME"]
	if home == "" {
		home = filepath.Join(c.Home, ".codex")
	}
	m, err := filepath.Glob(filepath.Join(home, "state_*.sqlite"))
	if err != nil {
		return "", err
	}
	best, bestN := "", -1
	for _, p := range m {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), "state_"), ".sqlite"))
		if err == nil && n > bestN {
			best, bestN = p, n
		}
	}
	if best == "" {
		return "", fmt.Errorf("no Codex state database under %s", home)
	}
	return best, nil
}

// CodexIndex belongs to one worker for one capture. Keep at most one
// read-only handle open per worker. Each query sees newly committed threads.
type CodexIndex struct {
	path string
	db   *sql.DB
}

func (index *CodexIndex) Close() {
	if index.db != nil {
		index.db.Close()
		index.db = nil
	}
}

func (index *CodexIndex) candidates(path, cwd string, sinceMS int64, argvThread string) ([]codexThread, error) {
	if index == nil {
		index = new(CodexIndex)
		defer index.Close()
	}
	if index.db == nil || index.path != path {
		index.Close()
		dsn := "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath() + "?mode=ro&_pragma=busy_timeout(2000)"
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		index.path, index.db = path, db
	}
	// Separate the predicates so SQLite can seek by (archived, cwd,
	// updated_at_ms) or by primary key. Keep the seconds fallback for older
	// rows. UNION counts an explicit resume in the directory only once.
	const visible = `
		SELECT id, COALESCE(name, ''), COALESCE(created_at_ms, created_at*1000), COALESCE(updated_at_ms, updated_at*1000), rollout_path
		FROM threads
		WHERE archived = 0 AND source NOT LIKE '%"subagent"%'`
	rows, err := index.db.Query(visible+` AND cwd = ?1 AND updated_at_ms >= ?2
		UNION `+visible+` AND cwd = ?1 AND updated_at_ms IS NULL AND updated_at*1000 >= ?2
		UNION `+visible+` AND id = ?3`, cwd, sinceMS, argvThread)
	if err != nil {
		return nil, fmt.Errorf("codex threads: %w", err)
	}
	defer rows.Close()
	var out []codexThread
	for rows.Next() {
		var t codexThread
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedMS, &t.UpdatedMS, &t.Rollout); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
