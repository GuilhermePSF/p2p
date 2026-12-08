//go:build !windows

package sys

// HideConsole is a no-op on non-Windows platforms.
func HideConsole() {}
