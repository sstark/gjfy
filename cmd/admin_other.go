//go:build !unix

package cmd

import (
	"errors"
	"net"
)

func listenAdminSocket(path string) (net.Listener, error) {
	return nil, errors.New("the admin socket is only supported on unix systems")
}
