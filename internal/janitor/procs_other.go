//go:build !linux

package janitor

// Processes returns no process: only Linux has /proc.
func Processes(map[int]string, int) []Process { return []Process{} }
