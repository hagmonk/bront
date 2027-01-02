//go:build linux || (darwin && cgo)

package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hagmonk/bront/internal/recovery/proc"
)

func TestAgyOpenLocks(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := Agy{Home: home}
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "presence")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	p, err := (proc.System{}).Inspect(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	p.Exe, p.Argv = "agy", []string{"agy"}
	check := func(want string, missing bool) {
		t.Helper()
		got, ok, err := a.Detect(Observation{Proc: p})
		if err != nil || !ok || got.ID != want || got.MissingLock != missing || got.Restorable() != (want != "") || (got.Unresolved == "") != (want != "") {
			t.Fatalf("want ID %q missing %t, got %+v, %t, %v", want, missing, got, ok, err)
		}
	}
	lock := func(id string) *os.File {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, id+".lock"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	const first = "01234567-1234-1234-1234-123456789abc"
	const next = "01234567-1234-1234-1234-123456789abd"
	check("", true)
	f := lock(first)
	check(first, false)
	g := lock(next)
	check("", false)
	f.Close()
	check(next, false)
	original := p.Start
	p.Start = original.Add(-time.Second)
	check("", true)
	p.Start = original
	g.Close()
	check("", true)
}
