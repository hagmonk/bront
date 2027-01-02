// Package proc reads what Rex does not report about a pane's foreground
// process: its full argument vector, its environment, its parent, and when it
// started.
package proc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Info describes one live process.
type Info struct {
	PID   int
	PPID  int
	Start time.Time
	Exe   string
	Argv  []string
	Env   map[string]string
}

// Inspector reads process information. The darwin implementation uses
// sysctl; the linux implementation reads /proc; tests substitute a map.
type Inspector interface {
	Inspect(pid int) (Info, error)
}

// ErrUnsupported is returned on platforms without an implementation.
var ErrUnsupported = errors.New("proc: process inspection is not supported on this platform")

// ParseProcArgs2 decodes the kern.procargs2 sysctl buffer: a native-endian
// int32 argc, the executable path, NUL padding, argc NUL-terminated
// arguments, then NUL-terminated KEY=VALUE environment strings ending at the
// first empty string.
func ParseProcArgs2(raw []byte) (exe string, argv []string, env map[string]string, err error) {
	if len(raw) < 4 {
		return "", nil, nil, fmt.Errorf("procargs2: buffer of %d bytes is shorter than argc", len(raw))
	}
	argc := int(int32(binary.LittleEndian.Uint32(raw[:4])))
	if argc < 0 {
		return "", nil, nil, fmt.Errorf("procargs2: negative argc %d", argc)
	}
	rest := raw[4:]
	end := bytes.IndexByte(rest, 0)
	if end < 0 {
		return "", nil, nil, errors.New("procargs2: executable path is not terminated")
	}
	exe = string(rest[:end])
	rest = rest[end:]
	for len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	argv = make([]string, 0, argc)
	for i := range argc {
		end = bytes.IndexByte(rest, 0)
		if end < 0 {
			return "", nil, nil, fmt.Errorf("procargs2: argument %d of %d is not terminated", i, argc)
		}
		argv = append(argv, string(rest[:end]))
		rest = rest[end+1:]
	}
	env = map[string]string{}
	for len(rest) > 0 {
		end = bytes.IndexByte(rest, 0)
		if end <= 0 {
			break
		}
		kv := string(rest[:end])
		rest = rest[end+1:]
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			env[k] = v
		}
	}
	return exe, argv, env, nil
}

// ParseProcStatBootTime extracts the system boot timestamp (btime, in seconds
// since the Unix epoch) from /proc/stat contents.
func ParseProcStatBootTime(raw []byte) (int64, error) {
	for _, line := range bytes.Split(raw, []byte{'\n'}) {
		if !bytes.HasPrefix(line, []byte("btime ")) {
			continue
		}
		fields := strings.Fields(string(line))
		if len(fields) < 2 {
			return 0, errors.New("proc/stat: malformed btime line")
		}
		var sec int64
		for _, ch := range fields[1] {
			if ch < '0' || ch > '9' {
				return 0, fmt.Errorf("proc/stat: invalid btime %q", fields[1])
			}
			sec = sec*10 + int64(ch-'0')
		}
		if sec <= 0 {
			return 0, fmt.Errorf("proc/stat: non-positive btime %d", sec)
		}
		return sec, nil
	}
	return 0, errors.New("proc/stat: btime entry not found")
}

// ParseLinuxProc decodes /proc/<pid>/{stat,cmdline,environ} plus the optional
// /proc/<pid>/exe target into Info. Comm names may contain whitespace,
// newlines, or parentheses, so the end of field 2 is always the last ')' byte.
func ParseLinuxProc(pid int, statRaw, cmdlineRaw, environRaw []byte, exeLink string, bootTimeSec, clkTck int64) (Info, error) {
	if clkTck <= 0 {
		return Info{}, fmt.Errorf("proc: invalid clock tick rate %d", clkTck)
	}
	openParen := bytes.IndexByte(statRaw, '(')
	closeParen := bytes.LastIndexByte(statRaw, ')')
	if openParen <= 0 || closeParen <= openParen || closeParen+2 >= len(statRaw) {
		return Info{}, errors.New("proc/stat: missing comm parentheses")
	}
	var statPID int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(statRaw[:openParen])), "%d", &statPID); err != nil {
		return Info{}, fmt.Errorf("proc/stat: bad pid prefix: %w", err)
	}
	if statPID != pid {
		return Info{}, fmt.Errorf("proc/stat: pid mismatch: got %d, want %d", statPID, pid)
	}
	// Fields after ") ": 0=state(3), 1=ppid(4), ..., 19=starttime(22).
	fields := strings.Fields(string(statRaw[closeParen+2:]))
	if len(fields) <= 19 {
		return Info{}, fmt.Errorf("proc/stat: expected at least 20 fields after comm, got %d", len(fields))
	}
	var ppid int
	if _, err := fmt.Sscanf(fields[1], "%d", &ppid); err != nil {
		return Info{}, fmt.Errorf("proc/stat: bad ppid %q: %w", fields[1], err)
	}
	var startTicks uint64
	if _, err := fmt.Sscanf(fields[19], "%d", &startTicks); err != nil {
		return Info{}, fmt.Errorf("proc/stat: bad starttime %q: %w", fields[19], err)
	}

	if len(cmdlineRaw) == 0 {
		return Info{}, errors.New("proc/cmdline: empty command line")
	}
	trimmedCmd := bytes.TrimSuffix(cmdlineRaw, []byte{0})
	rawArgs := bytes.Split(trimmedCmd, []byte{0})
	argv := make([]string, len(rawArgs))
	for i, a := range rawArgs {
		argv[i] = string(a)
	}
	exe := exeLink
	if exe == "" && len(argv) > 0 {
		exe = argv[0]
	}

	env := map[string]string{}
	for _, entry := range bytes.Split(environRaw, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		if k, v, ok := strings.Cut(string(entry), "="); ok && k != "" {
			env[k] = v
		}
	}

	secOffset := int64(startTicks / uint64(clkTck))
	nsecOffset := int64(startTicks%uint64(clkTck)) * (int64(time.Second) / clkTck)
	return Info{
		PID:   pid,
		PPID:  ppid,
		Start: time.Unix(bootTimeSec+secOffset, nsecOffset),
		Exe:   exe,
		Argv:  argv,
		Env:   env,
	}, nil
}

// OpenPaths returns files held open by the observed process. Descriptor
// inspection spans multiple system calls. Reject the result on PID reuse.
func (p Info) OpenPaths() ([]string, error) {
	if p.PID <= 0 || p.Start.IsZero() {
		return nil, errors.New("missing process identity")
	}
	paths, err := openPaths(p.PID)
	if err != nil {
		return nil, err
	}
	current, err := (System{}).Inspect(p.PID)
	if err != nil {
		return nil, err
	}
	if !current.Start.Equal(p.Start) {
		return nil, fmt.Errorf("pid %d changed while inspecting descriptors", p.PID)
	}
	return paths, nil
}
