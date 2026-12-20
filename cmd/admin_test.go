package cmd

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// withDefaultSocket makes path the default admin socket of the db and
// secret subcommands for the duration of the test.
func withDefaultSocket(t *testing.T, path string) {
	t.Helper()
	for _, f := range []*pflag.Flag{
		dbCmd.PersistentFlags().Lookup("admin-socket-path"),
		secretAddCmd.Flags().Lookup("admin-socket-path"),
	} {
		old := f.DefValue
		f.DefValue = path
		f.Value.Set(path)
		t.Cleanup(func() {
			f.DefValue = old
			f.Value.Set(old)
		})
	}
}

func TestAdminSocketDefaultPath(t *testing.T) {
	g := startInstance(t, &testAuth)
	withDefaultSocket(t, g.socket)
	t.Setenv("GJFY_URL", "")

	link, _, err := runGjfy(strings.NewReader("hunter2"), "secret", "add")
	if err != nil {
		t.Fatalf("secret add without options: %v", err)
	}
	dump, _, err := runGjfy(nil, "db", "export")
	if err != nil {
		t.Fatalf("db export without options: %v", err)
	}
	if !strings.Contains(dump, `"secret":"hunter2"`) || !strings.Contains(dump, linkID(t, link)) {
		t.Errorf("export does not contain the added secret: %s", dump)
	}
	_, stderr, err := runGjfy(strings.NewReader(dump), "db", "import")
	if err != nil || stderr != "imported 0 secrets, skipped 1\n" {
		t.Errorf("db import without options: %q, %v", stderr, err)
	}
}

func TestSecretAddPrefersURLFromEnv(t *testing.T) {
	g := startInstance(t, &testAuth)
	withDefaultSocket(t, filepath.Join(t.TempDir(), "missing.sock"))
	t.Setenv("GJFY_URL", g.api.URL)
	t.Setenv("GJFY_TOKEN", "footoken")
	// $GJFY_URL is used when no socket is given...
	if _, _, err := runGjfy(strings.NewReader("s"), "secret", "add"); err != nil {
		t.Errorf("secret add with GJFY_URL: %v", err)
	}
	// ...but an explicit socket wins over it
	if _, _, err := runGjfy(strings.NewReader("s"), "secret", "add", "--admin-socket-path", g.socket); err != nil {
		t.Errorf("secret add with --admin-socket-path and GJFY_URL: %v", err)
	}
}

func TestServerAdminSocketPathNeedsSwitch(t *testing.T) {
	_, _, err := runGjfy(nil, "server", "--admin-socket-path", filepath.Join(t.TempDir(), "a.sock"))
	if err == nil || err.Error() != "--admin-socket-path needs --enable-admin-socket" {
		t.Errorf("got %v, wanted error about missing --enable-admin-socket", err)
	}
}

func TestAdminSocketErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.sock")

	stale := filepath.Join(dir, "stale.sock")
	l, err := net.Listen("unix", stale)
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()

	tests := map[string]struct {
		path, err string
	}{
		"missing": {missing, "admin socket " + missing + " not found, is gjfy server running with --enable-admin-socket?"},
		"stale":   {stale, "nothing listens on admin socket " + stale + ", is gjfy server running?"},
	}
	if os.Getuid() != 0 { // root may use any socket
		g := startInstance(t, &testAuth)
		os.Chmod(g.socket, 0)
		tests["no permission"] = struct{ path, err string }{g.socket,
			"no permission to use admin socket " + g.socket + ", run as the user gjfy server runs as"}
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			for _, args := range [][]string{
				{"db", "export", "--admin-socket-path", test.path},
				{"db", "import", "--admin-socket-path", test.path},
				{"secret", "add", "--admin-socket-path", test.path},
			} {
				_, _, err := runGjfy(strings.NewReader("{}"), args...)
				if err == nil || err.Error() != test.err {
					t.Errorf("%s: got %v, wanted %q", strings.Join(args[:2], " "), err, test.err)
				}
			}
		})
	}
}
