//go:build darwin

package sysinfo

import "golang.org/x/sys/unix"

func totalMemoryBytes() (int64, error) {
	n, err := unix.SysctlUint64("hw.memsize")
	return int64(n), err
}
