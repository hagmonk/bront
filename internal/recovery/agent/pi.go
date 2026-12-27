package agent

import (
	"path/filepath"
	"strings"
)

type Pi struct{}

func (Pi) Harness() string { return "pi" }

// Pi normally reports its active id to Rex. Without that report a new
// session or fork cannot be linked by working directory alone.
func (Pi) Detect(o Observation) (Session, bool, error) {
	fg := o.Pane.Foreground()
	if fg == nil {
		return Session{}, false, nil
	}
	found := false
	for _, path := range []string{fg.Script, fg.Argv0, fg.Name, fg.InvokedPath, o.Proc.Exe} {
		if base(path) == "pi" || strings.HasSuffix(filepath.ToSlash(path), "/pi-coding-agent/dist/cli.js") {
			found = true
			break
		}
	}
	if !found {
		return Session{}, false, nil
	}
	args := argvTail(o.Proc.Argv)
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		switch name {
		case "--":
			goto parsed
		case "--print", "-p", "--no-session":
			return Session{}, false, nil
		case "--fork":
			return Session{Cwd: o.Cwd(), Unresolved: "Pi fork has no child record"}, true, nil
		}
	}
parsed:
	s := Session{Cwd: o.Cwd(), ID: explicitUUID(args, "--session", "--session-id")}
	if s.ID == "" {
		s.Unresolved = "no explicit Pi session UUID or native record"
	}
	return s, true, nil
}

func explicitUUID(args []string, names ...string) string {
	var id string
	for i, a := range args {
		if a == "--" {
			break
		}
		flag, val, ok := strings.Cut(a, "=")
		for _, name := range names {
			if flag != name {
				continue
			}
			if !ok && i+1 < len(args) {
				val = args[i+1]
			}
			if !uuidRe.MatchString(val) || id != "" && id != val {
				return ""
			}
			id = val
		}
	}
	return id
}
