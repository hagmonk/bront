package proc

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// System reads the process's command line and creation time, never its environment.
type System struct{}

func (System) Inspect(pid int) (Info, error) {
	if pid <= 0 {
		return Info{}, fmt.Errorf("invalid pid %d", pid)
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return Info{}, err
	}
	defer windows.CloseHandle(h)
	var start, end, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(h, &start, &end, &kernel, &user); err != nil {
		return Info{}, err
	}
	var bi windows.PROCESS_BASIC_INFORMATION
	var n uint32
	if err = windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&bi), uint32(unsafe.Sizeof(bi)), &n); err != nil {
		return Info{}, err
	}
	name := make([]uint16, 32768)
	size := uint32(len(name))
	if err = windows.QueryFullProcessImageName(h, 0, &name[0], &size); err != nil {
		return Info{}, err
	}
	// NT counted strings have 16-bit byte lengths, plus the string header.
	var line struct {
		Text windows.NTUnicodeString
		Data [32768]uint16
	}
	if err = windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&line), uint32(unsafe.Sizeof(line)), &n); err != nil {
		return Info{}, err
	}
	args, err := windows.DecomposeCommandLine(line.Text.String())
	if err != nil {
		return Info{}, err
	}
	return Info{PID: pid, PPID: int(bi.InheritedFromUniqueProcessId), Start: time.Unix(0, start.Nanoseconds()), Exe: windows.UTF16ToString(name[:size]), Argv: args}, nil
}
