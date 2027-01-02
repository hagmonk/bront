package agent

import (
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Agy holds a presence/<conversation UUID>.lock descriptor for its active chat.
type Agy struct{ Home string }

func (Agy) Harness() string { return "agy" }

var agyUUID = regexp.MustCompile("^[[:xdigit:]]{8}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{12}$")

func presenceID(files []string, dir string) (string, bool) {
	var id string
	for _, path := range files {
		if filepath.Dir(path) != dir {
			continue
		}
		candidate, ok := strings.CutSuffix(filepath.Base(path), ".lock")
		if !ok || !agyUUID.MatchString(candidate) {
			continue
		}
		if id != "" && id != candidate {
			return "", true
		}
		id = candidate
	}
	return id, false
}

func (a Agy) Detect(o Observation) (Session, bool, error) {
	if base(o.Proc.Exe) != "agy" || o.Proc.PID <= 0 {
		return Session{}, false, nil
	}
	args := argvTail(o.Proc.Argv)
	for _, v := range args {
		if v == "--" {
			break
		}
		n, _, _ := strings.Cut(v, "=")
		if n == "--print" || n == "-p" || n == "--prompt" {
			return Session{}, false, nil
		}
	}
	s := Session{Cwd: o.Cwd(), Sandbox: slices.Contains(args, "--sandbox") || slices.Contains(args, "--sandbox=true")}
	if runtime.GOOS == "windows" {
		s.ID = explicitUUID(args, "--conversation")
		if s.ID == "" {
			s.Unresolved = "no explicit agy conversation or native record"
		}
		return s, true, nil
	}
	dir := filepath.Join(a.Home, ".gemini", "antigravity-cli", "presence")
	files, err := o.Proc.OpenPaths()
	if err != nil {
		s.Unresolved = "could not inspect agy conversation locks"
		s.MissingLock = true
	} else {
		var conflict bool
		s.ID, conflict = presenceID(files, dir)
		if s.ID == "" {
			s.MissingLock = !conflict
			s.Unresolved = "no unique active agy conversation lock"
		}
	}
	return s, true, nil
}
