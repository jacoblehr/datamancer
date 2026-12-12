// Package sysinfo reports host resources used to size the engine: free disk
// space and physical memory. Probes return 0 with an error when the platform
// does not report a value.
package sysinfo

// FreeDiskBytes returns the bytes available to this user on dir's filesystem.
func FreeDiskBytes(dir string) (int64, error) { return freeDiskBytes(dir) }

// TotalMemoryBytes returns the host's physical memory.
func TotalMemoryBytes() (int64, error) { return totalMemoryBytes() }
