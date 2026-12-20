package cmd

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sstark/gjfy/httpio"
	"github.com/sstark/gjfy/store"
)

// startAdmin serves the admin handlers for st on a new socket and returns
// its path.
func startAdmin(t *testing.T, st *store.SecretStore) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "admin.sock")
	l, err := listenAdminSocket(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: httpio.AdminMux(st)}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return path
}

func TestListenAdminSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.sock")
	l, err := listenAdminSocket(path)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("socket has mode %o, wanted 600", perm)
	}
	if _, err := listenAdminSocket(path); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Errorf("second listener on a socket in use: got %v, wanted error", err)
	}
	l.Close()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("socket not removed on close")
	}
}

func TestListenAdminSocketStale(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
	l, err = listenAdminSocket(path)
	if err != nil {
		t.Fatalf("stale socket not replaced: %v", err)
	}
	l.Close()
}

func TestListenAdminSocketNotASocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.sock")
	os.WriteFile(path, []byte("keep me"), 0o600)
	if _, err := listenAdminSocket(path); err == nil {
		t.Errorf("listening over a regular file succeeded")
	}
	if b, _ := os.ReadFile(path); string(b) != "keep me" {
		t.Errorf("regular file was changed")
	}
}

func TestListenAdminSocketPathTooLong(t *testing.T) {
	path := filepath.Join(t.TempDir(), strings.Repeat("x", 110))
	if _, err := listenAdminSocket(path); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("got %v, wanted path too long error", err)
	}
}

func TestDbExportImport(t *testing.T) {
	src := store.New()
	src.NewEntry("secret1", 2, 1, "a@example.org", "id1")
	src.NewEntry("secret2", 1, 3, "b@example.org", "id2")
	dst := store.New()
	srcSock, dstSock := startAdmin(t, src), startAdmin(t, dst)

	var dump, out bytes.Buffer
	if err := dbExport(srcSock, &dump); err != nil {
		t.Fatal(err)
	}
	if err := dbImport(dstSock, &dump, &out); err != nil {
		t.Fatal(err)
	}
	if want := "imported 2 secrets, skipped 0\n"; out.String() != want {
		t.Errorf("got %q, wanted %q", out.String(), want)
	}
	// compare as JSON, which drops the monotonic clock reading of time.Time
	srcJSON, _ := json.Marshal(src.Export())
	dstJSON, _ := json.Marshal(dst.Export())
	if !bytes.Equal(srcJSON, dstJSON) {
		t.Errorf("stores differ after import:\n%v\n%v", src.Export(), dst.Export())
	}
}

func TestDbErrors(t *testing.T) {
	sock := startAdmin(t, store.New())
	var out bytes.Buffer
	err := dbImport(sock, strings.NewReader(`{"version":99}`), &out)
	if err == nil || err.Error() != "server: unsupported dump version 99" {
		t.Errorf("got %v, wanted unsupported version error", err)
	}
	missing := filepath.Join(t.TempDir(), "missing.sock")
	if err := dbExport(missing, &out); err == nil {
		t.Errorf("export from missing socket succeeded")
	}
	if err := dbImport(missing, strings.NewReader("{}"), &out); err == nil {
		t.Errorf("import to missing socket succeeded")
	}
}
