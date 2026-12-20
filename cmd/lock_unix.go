//go:build unix

package cmd

import (
	"os"
	"syscall"
)

// lockFile locks f exclusively until it is closed.
func lockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}
