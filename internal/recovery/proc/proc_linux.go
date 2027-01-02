//go:build linux

package proc

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// linuxUserHZ is the fixed USER_HZ clock rate Linux uses when formatting
// /proc/<pid>/stat starttime ticks across x86_64 and arm64 kernels.
const linuxUserHZ = 100

var readBootTime = sync.OnceValues(func() (int64, error) {
	raw, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, fmt.Errorf("read /proc/stat: %w", err)
	}
	return ParseProcStatBootTime(raw)
})

// System inspects live processes via Linux /proc.
type System struct{}

// Inspect returns argv, environment, parent, executable path, and start time
// for pid from /proc/<pid>.
func (System) Inspect(pid int) (Info, error) {
	if pid <= 0 {
		return Info{}, fmt.Errorf("invalid pid %d", pid)
	}
	base := filepath.Join("/proc", strconv.Itoa(pid))
	statRaw, err := os.ReadFile(filepath.Join(base, "stat"))
	if err != nil {
		return Info{}, fmt.Errorf("read %s/stat: %w", base, err)
	}
	cmdlineRaw, err := os.ReadFile(filepath.Join(base, "cmdline"))
	if err != nil {
		return Info{}, fmt.Errorf("read %s/cmdline: %w", base, err)
	}
	environRaw, err := os.ReadFile(filepath.Join(base, "environ"))
	if err != nil {
		return Info{}, fmt.Errorf("read %s/environ: %w", base, err)
	}
	exeLink, err := os.Readlink(filepath.Join(base, "exe"))
	if err != nil {
		exeLink = ""
	} else {
		exeLink = strings.TrimSuffix(exeLink, " (deleted)")
	}
	bootSec, err := readBootTime()
	if err != nil {
		return Info{}, err
	}
	info, err := ParseLinuxProc(pid, statRaw, cmdlineRaw, environRaw, exeLink, bootSec, linuxUserHZ)
	if err != nil {
		return Info{}, fmt.Errorf("pid %d: %w", pid, err)
	}
	return info, nil
}

func openPaths(pid int) ([]string, error) {
	dir := filepath.Join("/proc", strconv.Itoa(pid), "fd")
	fds, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, fd := range fds {
		path, err := os.Readlink(filepath.Join(dir, fd.Name()))
		if os.IsNotExist(err) {
			continue // closed since ReadDir
		}
		if err != nil {
			return nil, err
		}
		if filepath.IsAbs(path) {
			paths = append(paths, path)
		}
	}
	return paths, nil
}
