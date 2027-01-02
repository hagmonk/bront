package agent

import (
	"path/filepath"
	"testing"
)

func TestPresenceID(t *testing.T) {
	dir := filepath.Clean("/home/test/presence")
	const id = "12345678-1234-1234-1234-123456789abc"
	first := filepath.Join(dir, id+".lock")
	other := filepath.Join(dir, "12345678-1234-1234-1234-123456789abd.lock")
	for _, tc := range []struct {
		files    []string
		id       string
		conflict bool
	}{
		{[]string{first, first}, id, false},
		{[]string{filepath.Join("/tmp", id+".lock"), first + ".bak", filepath.Join(dir, "bad.lock"), "/tmp/x\nn" + first}, "", false},
		{[]string{first, other}, "", true},
	} {
		if got, conflict := presenceID(tc.files, dir); got != tc.id || conflict != tc.conflict {
			t.Errorf("presenceID(%q) = %q, %t, want %q, %t", tc.files, got, conflict, tc.id, tc.conflict)
		}
	}
}
