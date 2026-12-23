//go:build !linux && !windows

package backup

func diskFree(string) (uint64, bool) { return 0, false }
