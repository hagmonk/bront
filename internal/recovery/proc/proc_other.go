//go:build !darwin && !linux && !windows

package proc

// System is unimplemented off macOS, Windows and Linux; FreeBSD servers would need a
// kvm reader.
type System struct{}

// Inspect always fails with ErrUnsupported.
func (System) Inspect(int) (Info, error) { return Info{}, ErrUnsupported }
