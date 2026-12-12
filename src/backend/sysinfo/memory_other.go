//go:build !linux && !darwin && !windows

package sysinfo

import "errors"

func totalMemoryBytes() (int64, error) {
	return 0, errors.New("sysinfo: physical memory is not reported on this platform")
}
