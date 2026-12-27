package agent

import (
	"path/filepath"
	"testing"
)

func TestPresenceID(t *testing.T) {
	dir := filepath.Clean("/home/test/presence")
	const id = "12345678-1234-1234-1234-123456789abc"
	first := "n" + dir + "/" + id + ".lock\n"
	for input, want := range map[string]string{
		first: id, first + first: id, "n/tmp/" + id + ".lock\n": "",
		first + "n" + dir + "/12345678-1234-1234-1234-123456789abd.lock\n": "",
	} {
		if got, _ := presenceID(input, dir); got != want {
			t.Errorf("presenceID(%q) = %q, want %q", input, got, want)
		}
	}
	if _, conflict := presenceID(first+"n"+dir+"/12345678-1234-1234-1234-123456789abd.lock\n", dir); !conflict {
		t.Fatal("conflicting locks treated as missing")
	}
}
