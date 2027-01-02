//go:build !windows

package recovery

import (
	"testing"

	"github.com/hagmonk/bront/internal/recovery/agent"
	"github.com/hagmonk/bront/internal/recovery/proc"
)

func TestProfileDispatch(t *testing.T) {
	_, f, e := fixture(t)
	opts := profiles{claude: true, agy: true}
	e.Agent = agent.Session{Harness: "claude", ID: "chat"}
	p := proc.Info{Argv: []string{"claude", "--resume", "old", "--model", "opus", "--effort=high", "--permission-mode", "default", "--", "--model", "prompt"}, Env: map[string]string{"CLAUDE_ACCOUNT": "03"}}
	(profiles{}).capture(&e.Agent, p)
	if e.Agent.ClaudeAccount != "" || e.Agent.ClaudeModel != "" {
		t.Fatal("unexpected profile capture")
	}
	opts.capture(&e.Agent, p)
	if line, _, _ := opts.plan(e, f.state, nil); line != "env CLAUDE_ACCOUNT=03 claude --model opus --effort high --resume chat" {
		t.Fatal(line)
	}
	if line, _, _ := (profiles{}).plan(e, f.state, nil); line != "claude --resume chat" {
		t.Fatal(line)
	}
	e.Agent.ClaudeAccount = "03\rcommand"
	e.Agent.ClaudeModel = "$(cmd)"
	e.Agent.ClaudeEffort = "--help"
	if line, _, _ := opts.plan(e, f.state, nil); line != "claude --resume chat" {
		t.Fatal(line)
	}
}

func TestAgyPermissionOptIn(t *testing.T) {
	_, f, e := fixture(t)
	opts := profiles{agy: true}
	const bypass = "--dangerously-skip-permissions"
	for _, args := range [][]string{{"--", bypass}, {"prompt", bypass}, {"--model", bypass}, {bypass, bypass + "=false"}, {bypass + "=false"}} {
		s := agent.Session{Harness: "agy"}
		opts.capture(&s, proc.Info{Argv: append([]string{"agy"}, args...)})
		if s.AgySkipPermissions {
			t.Fatal(args)
		}
	}
	e.Agent = agent.Session{Harness: "agy", ID: "chat"}
	p := proc.Info{Argv: []string{"agy", bypass, "--conversation", "chat"}}
	(profiles{}).capture(&e.Agent, p)
	if e.Agent.AgySkipPermissions {
		t.Fatal("unexpected permission capture")
	}
	opts.capture(&e.Agent, p)
	if line, _, _ := opts.plan(e, f.state, nil); line != "agy "+bypass+" --conversation chat" {
		t.Fatal(line)
	}
	if line, _, _ := (profiles{}).plan(e, f.state, nil); line != "agy --conversation chat" {
		t.Fatal(line)
	}
	e.Agent.Sandbox = true
	if line, _, _ := opts.plan(e, f.state, nil); line != "agy --sandbox --conversation chat" {
		t.Fatal(line)
	}
}
