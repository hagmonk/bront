package agent

import (
	"testing"

	"github.com/hagmonk/bront/internal/recovery/proc"
)

func TestPiExplicitSession(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--session", id}, id},
		{[]string{"--session-id=" + id}, id},
		{[]string{"--fork", id}, ""},
		{[]string{"--session", "111"}, ""},
		{[]string{"--", "--session", id}, ""},
		{[]string{"--session", id, "--session-id", "22222222-2222-2222-2222-222222222222"}, ""},
	} {
		o := Observation{Pane: pane("pi", "/src", "", 1), Proc: proc.Info{PID: 1, Argv: append([]string{"pi"}, tc.args...)}}
		s, ok, err := (Pi{}).Detect(o)
		if err != nil || !ok || s.ID != tc.want {
			t.Fatalf("args %v, got %+v %v", tc.args, s, err)
		}
	}
}
