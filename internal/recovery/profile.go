package recovery

import (
	"regexp"
	"runtime"
	"strings"

	"github.com/hagmonk/bront/internal/recovery/agent"
	"github.com/hagmonk/bront/internal/recovery/proc"
)

// Both capture and dispatch require an explicit choice. Never serialize an
// argument vector or a wrapper path. A saved snapshot is not shell input.
type profiles struct {
	claude bool
	agy    bool
}

var accountNumber = regexp.MustCompile("^[0-9]{2}$")
var modelName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]{0,100}$")

func (opts profiles) capture(s *agent.Session, p proc.Info) {
	if runtime.GOOS == "windows" || len(p.Argv) == 0 {
		return
	}
	args := p.Argv[1:]
	switch {
	case opts.agy && s.Harness == "agy":
		// Only recognize the leading switch used by the launcher. A switch
		// appearing inside a prompt or another flag's value grants nothing.
		if len(args) == 0 || args[0] != "--dangerously-skip-permissions" || s.Sandbox {
			return
		}
		for _, v := range args[1:] {
			if strings.HasPrefix(v, "--dangerously-skip-permissions") {
				return
			}
		}
		s.AgySkipPermissions = true
	case opts.claude && s.Harness == "claude":
		if a := p.Env["CLAUDE_ACCOUNT"]; accountNumber.MatchString(a) {
			s.ClaudeAccount = a
		}
		captureClaudeOptions(s, args)
	}
}

func captureClaudeOptions(s *agent.Session, args []string) {
	for len(args) > 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch name {
		case "--dangerously-skip-permissions", "--allow-dangerously-skip-permissions":
			continue
		case "--model", "--effort", "--resume", "-r", "--permission-mode":
			if !inline {
				if len(args) == 0 {
					return
				}
				value, args = args[0], args[1:]
			}
			if modelName.MatchString(value) {
				switch name {
				case "--model":
					s.ClaudeModel = value
				case "--effort":
					s.ClaudeEffort = value
				}
			}
		default:
			return
		}
	}
}

func (opts profiles) launch(s agent.Session) string {
	if runtime.GOOS == "windows" {
		return s.Harness
	}
	switch {
	case opts.agy && s.Harness == "agy" && s.AgySkipPermissions && !s.Sandbox:
		return "agy --dangerously-skip-permissions"
	case opts.claude && s.Harness == "claude":
		line := "claude"
		if accountNumber.MatchString(s.ClaudeAccount) {
			line = "env CLAUDE_ACCOUNT=" + s.ClaudeAccount + " claude"
		}
		if modelName.MatchString(s.ClaudeModel) {
			line += " --model " + s.ClaudeModel
		}
		if modelName.MatchString(s.ClaudeEffort) {
			line += " --effort " + s.ClaudeEffort
		}
		return line
	}
	return s.Harness
}
