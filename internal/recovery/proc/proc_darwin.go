//go:build darwin

package proc

import (
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// System inspects live processes with sysctl.
type System struct{}

// Inspect returns argv, environment, parent, and start time for pid. Reading
// another user's process arguments fails with EPERM; Rex panes run as the
// operator, so that only happens for processes this tool has no business with.
func (System) Inspect(pid int) (Info, error) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return Info{}, fmt.Errorf("kern.proc.pid %d: %w", pid, err)
	}
	if int(kp.Proc.P_pid) != pid {
		return Info{}, fmt.Errorf("kern.proc.pid %d: process does not exist", pid)
	}
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return Info{}, fmt.Errorf("kern.procargs2 %d: %w", pid, err)
	}
	exe, argv, env, err := ParseProcArgs2(raw)
	if err != nil {
		return Info{}, fmt.Errorf("pid %d: %w", pid, err)
	}
	st := kp.Proc.P_starttime
	return Info{
		PID:   pid,
		PPID:  int(kp.Eproc.Ppid),
		Start: time.Unix(st.Sec, int64(st.Usec)*int64(time.Microsecond)),
		Exe:   exe,
		Argv:  argv,
		Env:   env,
	}, nil
}
