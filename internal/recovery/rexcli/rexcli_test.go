package rexcli

import (
	"encoding/json"
	"testing"
)

const sample = `{"instance_id":"i-1","panes":[
 {"session_id":"session:s","session":"Sysadmin","window_id":"window:w","window":"W","block_id":"block:shell","label":"shell",
  "process":{"child":{"pid":10,"name":"login"},"ancestors":[{"pid":10,"name":"login"}],"foreground":{"pid":11,"name":"bash","argv0":"-bash","cwd":"/src"}},
  "title":{"title":"bash"}},
 {"session_id":"session:s","block_id":"block:agent",
  "process":{"child":{"pid":20,"name":"login"},"ancestors":[{"pid":21,"name":"bash"},{"pid":20,"name":"login"}],"foreground":{"pid":22,"name":"codex","cwd":"/src"}},
  "title":{"title":"⠏ Investigate","owner":{"pid":22,"name":"codex"}}},
 {"session_id":"session:s","block_id":"block:broken","error":"process: gone"}
]}`

func TestStateDecode(t *testing.T) {
	var st State
	if err := json.Unmarshal([]byte(sample), &st); err != nil {
		t.Fatal(err)
	}
	if st.InstanceID != "i-1" || len(st.Panes) != 3 {
		t.Fatalf("got %+v", st)
	}
	shell, _ := st.Pane("block:shell")
	agent, _ := st.Pane("block:agent")
	broken, _ := st.Pane("block:broken")
	if !shell.AtShell() {
		t.Error("shell pane not at shell")
	}
	if agent.AtShell() {
		t.Error("agent pane reported at shell")
	}
	if broken.AtShell() || broken.Foreground() != nil || broken.TitleText() != "" {
		t.Error("broken pane must be unknown, not at shell")
	}
	if agent.TitleText() != "⠏ Investigate" {
		t.Errorf("title = %q", agent.TitleText())
	}
}

func TestStateDecodeEmptyLuaTable(t *testing.T) {
	var st State
	if err := json.Unmarshal([]byte(`{"instance_id":"i","panes":{}}`), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Panes) != 0 {
		t.Fatalf("panes = %v", st.Panes)
	}
}

func TestAtShellRequiresShellAndOwnership(t *testing.T) {
	login := Process{PID: 10, Name: "login", Path: "/usr/bin/login"}
	shell := Process{PID: 11, Name: "bash", Argv0: "-bash", Path: "/opt/homebrew/bin/bash"}
	agent := Process{PID: 12, Name: "agy", Path: "/home/test/.local/bin/agy"}
	nested := Process{PID: 13, Name: "zsh"}
	for _, tc := range []struct {
		name      string
		child, fg Process
		ancestors []Process
		want      bool
	}{
		{"direct shell", shell, shell, nil, true},
		{"login shell", login, shell, []Process{login}, true},
		{"login still starting", login, login, nil, false},
		{"picker agent", agent, agent, nil, false},
		{"agent after exec", login, agent, []Process{login}, false},
		{"agent's own shell", agent, nested, []Process{agent}, false},
		{"nested shell", login, nested, []Process{shell, login}, false},
		{"missing parent", login, shell, nil, false},
		{"inconsistent executable", login, Process{PID: 11, Name: "bash", Path: agent.Path}, []Process{login}, false},
		{"missing PID", Process{Name: "bash"}, Process{Name: "bash"}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Pane{Process: &ProcessState{Child: &tc.child, Foreground: &tc.fg, Ancestors: tc.ancestors}}
			if p.AtShell() != tc.want {
				t.Fatalf("AtShell() = %t, want %t", p.AtShell(), tc.want)
			}
		})
	}
}
