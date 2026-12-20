//go:build unix

package cmd

import (
	"fmt"
	"net"
	"os"
	"syscall"
)

// listenAdminSocket creates the admin socket at path, accessible only by
// the user gjfy runs as. A stale socket left by a previous run is
// replaced, anything else at path is left alone.
func listenAdminSocket(path string) (net.Listener, error) {
	// the limit of most unix systems, including the terminating NUL
	if len(path) > 103 {
		return nil, fmt.Errorf("socket path %s is too long, at most 103 bytes are allowed", path)
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("%s exists and is not a socket", path)
		}
		if c, err := net.Dial("unix", path); err == nil {
			c.Close()
			return nil, fmt.Errorf("%s is in use by another process", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	// Set the umask while creating the socket, so it is never accessible
	// by others, not even for a moment.
	old := syscall.Umask(0o177)
	l, err := net.Listen("unix", path)
	syscall.Umask(old)
	return l, err
}
