//go:build !windows

package main

func hasConsole() bool { return true }

// runWithTray is Windows only; elsewhere DriveFlix runs in the terminal.
func runWithTray(func() (string, error)) (string, error, bool) { return "", nil, false }
