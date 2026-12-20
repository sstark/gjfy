package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"syscall"
)

// defaultAdminSocketPath is where the server creates the admin socket and
// where the db and secret subcommands look for it.
const defaultAdminSocketPath = "/run/gjfy/admin.sock"

// adminSocketError explains why the admin socket at path could not be used.
func adminSocketError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("admin socket %s not found, is gjfy server running with --enable-admin-socket?", path)
	case errors.Is(err, syscall.ECONNREFUSED):
		return fmt.Errorf("nothing listens on admin socket %s, is gjfy server running?", path)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("no permission to use admin socket %s, run as the user gjfy server runs as", path)
	}
	return err
}
