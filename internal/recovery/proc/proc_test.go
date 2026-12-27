package proc

import (
	"encoding/binary"
	"os"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"
)

func procargs2(exe string, argv, env []string) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(argv)))
	b = append(b, exe...)
	b = append(b, 0, 0, 0, 0) // terminator plus alignment padding
	for _, a := range argv {
		b = append(b, a...)
		b = append(b, 0)
	}
	for _, e := range env {
		b = append(b, e...)
		b = append(b, 0)
	}
	b = append(b, 0)
	return append(b, "ptr_munge=x"...) // apple strings follow the empty terminator
}

func TestParseProcArgs2(t *testing.T) {
	raw := procargs2("/opt/bin/codex",
		[]string{"codex", "--search", "resume", "-C", "/src/a b", "01a1"},
		[]string{"HOME=/home/test", "CODEX_HOME=/home/test/.codex", "EQ=a=b"})
	exe, argv, env, err := ParseProcArgs2(raw)
	if err != nil {
		t.Fatal(err)
	}
	if exe != "/opt/bin/codex" {
		t.Errorf("exe = %q", exe)
	}
	if want := []string{"codex", "--search", "resume", "-C", "/src/a b", "01a1"}; !reflect.DeepEqual(argv, want) {
		t.Errorf("argv = %q, want %q", argv, want)
	}
	if env["CODEX_HOME"] != "/home/test/.codex" || env["EQ"] != "a=b" {
		t.Errorf("env = %v", env)
	}
	if _, ok := env["ptr_munge"]; ok {
		t.Error("parsed past the environment terminator")
	}
}

func TestParseProcArgs2Truncated(t *testing.T) {
	raw := procargs2("/bin/sh", []string{"sh", "-c"}, nil)
	for _, n := range []int{0, 3, 6, 12} {
		if _, _, _, err := ParseProcArgs2(raw[:n]); err == nil {
			t.Errorf("len %d: expected error", n)
		}
	}
}

func TestInspectSelf(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("unsupported operating system")
	}
	t.Setenv("BRONT_PROBE", "1")
	info, err := System{}.Inspect(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if info.PPID != os.Getppid() {
		t.Errorf("ppid = %d, want %d", info.PPID, os.Getppid())
	}
	if !slices.Equal(info.Argv, os.Args) {
		t.Errorf("argv = %q, want %q", info.Argv, os.Args)
	}
	if d := time.Since(info.Start); d < 0 || d > 10*time.Minute {
		t.Errorf("start %v is implausible", info.Start)
	}
	// The kernel copy of the environment is the one exec saw; Setenv after
	// start is not visible, but HOME is always inherited.
	if runtime.GOOS != "windows" && info.Env["HOME"] == "" {
		t.Error("HOME missing from environment")
	}
}

func TestParseProcStatBootTime(t *testing.T) {
	raw := []byte("cpu  100 0 50 1000\nintr 500\nbtime 1766360000\nprocesses 42\n")
	got, err := ParseProcStatBootTime(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got != 1766360000 {
		t.Fatalf("btime = %d, want 1766360000", got)
	}
	if _, err := ParseProcStatBootTime([]byte("cpu 1 2 3\n")); err == nil {
		t.Fatal("expected missing btime error")
	}
}

func TestParseLinuxProc(t *testing.T) {
	// Include spaces, newlines, and nested parentheses inside comm (field 2).
	stat := []byte("4242 (codex (worker)\n1) S 3100 4242 3100 34816 4242 4194304 120 0 1 0 15 4 0 0 20 0 4 0 1250 12345678 1024 18446744073709551615 1 1 0 0 0 0 0 0 0 0 0 0 17 2 0 0 0 0 0\n")
	cmdline := []byte("codex\x00resume\x000198abcd-1234\x00")
	environ := []byte("HOME=/home/sprite\x00CODEX_HOME=/home/sprite/.codex\x00EQ=x=y\x00")

	info, err := ParseLinuxProc(4242, stat, cmdline, environ, "/usr/local/bin/codex", 1766360000, 100)
	if err != nil {
		t.Fatal(err)
	}
	if info.PID != 4242 || info.PPID != 3100 {
		t.Fatalf("pid/ppid = %d/%d, want 4242/3100", info.PID, info.PPID)
	}
	if info.Exe != "/usr/local/bin/codex" {
		t.Fatalf("exe = %q", info.Exe)
	}
	if want := []string{"codex", "resume", "0198abcd-1234"}; !slices.Equal(info.Argv, want) {
		t.Fatalf("argv = %q, want %q", info.Argv, want)
	}
	if info.Env["HOME"] != "/home/sprite" || info.Env["CODEX_HOME"] != "/home/sprite/.codex" || info.Env["EQ"] != "x=y" {
		t.Fatalf("env = %v", info.Env)
	}
	wantStart := time.Unix(1766360012, 500_000_000)
	if !info.Start.Equal(wantStart) {
		t.Fatalf("start = %v, want %v", info.Start, wantStart)
	}
}

func TestParseLinuxProcErrors(t *testing.T) {
	validCmd := []byte("sh\x00")
	if _, err := ParseLinuxProc(99, []byte("100 (sh) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 50"), validCmd, nil, "", 1700000000, 100); err == nil {
		t.Fatal("expected pid mismatch error")
	}
	if _, err := ParseLinuxProc(100, []byte("100 (sh) S 1 1"), validCmd, nil, "", 1700000000, 100); err == nil {
		t.Fatal("expected truncated stat fields error")
	}
	if _, err := ParseLinuxProc(100, []byte("100 (kthreadd) S 0 0 0 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 50"), nil, nil, "", 1700000000, 100); err == nil {
		t.Fatal("expected empty cmdline error")
	}
}
