//go:build !unix

package cmd

import "os"

// lockFile does nothing on systems without flock.
func lockFile(f *os.File) error {
	return nil
}
