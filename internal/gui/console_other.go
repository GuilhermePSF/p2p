//go:build !windows

package gui

// HideConsole is a no-op on non-Windows platforms.
func HideConsole() {}
