package proc

// #include <libproc.h>
import "C"

import (
	"fmt"
	"syscall"
	"unsafe"
)

// A full buffer may have cut off another lock. Retry a growing table a
// bounded number of times, then fail without returning partial evidence.
func descriptors(pid C.int) ([]C.struct_proc_fdinfo, error) {
	const size = C.sizeof_struct_proc_fdinfo
	n, err := C.proc_pidinfo(pid, C.PROC_PIDLISTFDS, 0, nil, 0)
	if n <= 0 {
		return nil, fmt.Errorf("size descriptor table for %d: %w", pid, err)
	}
	count := int(n)/size + 16
	for range 3 {
		table := make([]C.struct_proc_fdinfo, count)
		n, err = C.proc_pidinfo(pid, C.PROC_PIDLISTFDS, 0, unsafe.Pointer(&table[0]), C.int(count*size))
		if n <= 0 {
			return nil, fmt.Errorf("list descriptors for %d: %w", pid, err)
		}
		if int(n) < count*size && n%size == 0 {
			return table[:n/size], nil
		}
		count *= 2
	}
	return nil, fmt.Errorf("incomplete descriptor table for pid %d", pid)
}

func openPaths(pid int) ([]string, error) {
	fds, err := descriptors(C.int(pid))
	if err != nil {
		return nil, err
	}
	var paths []string
	// proc_pidfdinfo fills this buffer synchronously. GoString copies the path.
	var info C.struct_vnode_fdinfowithpath
	for _, fd := range fds {
		if fd.proc_fdtype != C.PROX_FDTYPE_VNODE {
			continue
		}
		const size = C.sizeof_struct_vnode_fdinfowithpath
		n, err := C.proc_pidfdinfo(C.int(pid), C.int(fd.proc_fd), C.PROC_PIDFDVNODEPATHINFO, unsafe.Pointer(&info), size)
		if n <= 0 {
			if err == syscall.EBADF || err == syscall.ENOENT {
				continue // closed after enumeration
			}
			return nil, fmt.Errorf("read pid %d descriptor %d: %w", pid, fd.proc_fd, err)
		}
		if n != size || info.pvip.vip_path[len(info.pvip.vip_path)-1] != 0 {
			return nil, fmt.Errorf("invalid vnode path for pid %d descriptor %d", pid, fd.proc_fd)
		}
		paths = append(paths, C.GoString(&info.pvip.vip_path[0]))
	}
	return paths, nil
}
