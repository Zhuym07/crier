//go:build !windows

package crier

import (
	"os"
	"syscall"
)

// Linux has no DPAPI equivalent, so credentials are stored as written. The
// config directory is created 0700 and files 0600, and in a container they live
// in a private volume, which is the boundary this deployment relies on.
func encrypt(*string) error { return nil }

func decrypt(*string) error { return nil }

// setAutoStart has no meaning in a container; restarts belong to the orchestrator.
func setAutoStart(bool) error { return nil }

// replaceFile renames over the target, which POSIX guarantees is atomic.
func replaceFile(from, to string) error { return os.Rename(from, to) }

// hideWindow only exists to suppress the console window Windows gives each
// child process, so there is nothing to set on other platforms.
func hideWindow() *syscall.SysProcAttr { return nil }
