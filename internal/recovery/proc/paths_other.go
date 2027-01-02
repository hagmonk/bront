//go:build !linux && (!darwin || !cgo)

package proc

func openPaths(int) ([]string, error) { return nil, ErrUnsupported }
