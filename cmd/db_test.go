package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/sstark/gjfy/httpio"
	"github.com/sstark/gjfy/store"
	"github.com/sstark/gjfy/tokendb"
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
	srv := &http.Server{Handler: httpio.AdminMux(st, "http://localhost:9154")}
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

// gjfyInstance is a server as "gjfy server --admin-socket" sets it up: one
// store behind both the public API and the admin socket.
type gjfyInstance struct {
	api    *httptest.Server
	socket string
}

func startInstance(t *testing.T, auth *tokendb.TokenDB) gjfyInstance {
	t.Helper()
	memstore := store.New()
	mux := http.NewServeMux()
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	socket := filepath.Join(t.TempDir(), "admin.sock")
	serveAdminSocket(socket, memstore, api.URL)
	mux.Handle(httpio.ApiNew, httpio.HandleApiNew(memstore, api.URL, auth))
	mux.Handle(httpio.ApiGet, httpio.HandleApiGet(memstore, api.URL, false))
	return gjfyInstance{api, socket}
}

// getSecret retrieves a secret through the public API, which counts a click.
func (g gjfyInstance) getSecret(t *testing.T, id string) (status int, entry store.StoreEntryInfo) {
	t.Helper()
	resp, err := http.Get(g.api.URL + httpio.ApiGet + id)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	json.NewDecoder(resp.Body).Decode(&entry)
	return resp.StatusCode, entry
}

// resetFlags sets all flags of cmd and its subcommands back to their
// defaults, as cobra keeps values and "changed" state between runs.
func resetFlags(cmd *cobra.Command) {
	reset := func(f *pflag.Flag) {
		f.Value.Set(f.DefValue)
		f.Changed = false
	}
	cmd.Flags().VisitAll(reset)
	cmd.PersistentFlags().VisitAll(reset)
	for _, sub := range cmd.Commands() {
		resetFlags(sub)
	}
}

// runGjfy runs the gjfy command line with args and the given stdin.
func runGjfy(in io.Reader, args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	rootCmd.SetArgs(args)
	rootCmd.SetIn(in)
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&errOut)
	defer func() {
		resetFlags(rootCmd)
		rootCmd.SetArgs(nil)
		rootCmd.SetIn(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	}()
	err = rootCmd.Execute()
	return out.String(), errOut.String(), err
}

// TestDbEndToEnd moves a partly used secret from one server to another with
// the gjfy db subcommands, as done when restarting gjfy.
func TestDbEndToEnd(t *testing.T) {
	if _, _, err := runGjfy(nil, "db", "export"); err == nil || !strings.Contains(err.Error(), "admin-socket") {
		t.Errorf("db export without --admin-socket: got %v, wanted required flag error", err)
	}

	auth := tokendb.MakeTokenDB([]byte(`[{"token": "footoken", "email": "test@example.org"}]`))
	old := startInstance(t, &auth)

	resp, err := http.Post(old.api.URL+httpio.ApiNew, "application/json",
		strings.NewReader(`{"auth_token": "footoken", "secret": "hunter2", "max_clicks": 2}`))
	if err != nil {
		t.Fatal(err)
	}
	var created store.StoreEntryInfo
	json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("creating secret: got status %v", resp.StatusCode)
	}
	if status, e := old.getSecret(t, created.Id); status != http.StatusOK || e.Secret != "hunter2" {
		t.Fatalf("first click on old server: got %v, %v", status, e)
	}

	dump, _, err := runGjfy(nil, "db", "export", "--admin-socket", old.socket)
	if err != nil {
		t.Fatalf("db export: %v", err)
	}

	restarted := startInstance(t, &auth)
	_, stderr, err := runGjfy(strings.NewReader(dump), "db", "import", "--admin-socket", restarted.socket)
	if err != nil {
		t.Fatalf("db import: %v", err)
	}
	if want := "imported 1 secrets, skipped 0\n"; stderr != want {
		t.Errorf("db import printed %q, wanted %q", stderr, want)
	}

	// the click made before the restart still counts: one click is left
	status, e := restarted.getSecret(t, created.Id)
	if status != http.StatusOK || e.Secret != "hunter2" || e.Clicks != 1 || !e.DateAdded.Equal(created.DateAdded) {
		t.Errorf("click on restarted server: got %v, %v", status, e)
	}
	if status, _ := restarted.getSecret(t, created.Id); status != http.StatusNotFound {
		t.Errorf("third click: got status %v, wanted %v", status, http.StatusNotFound)
	}

	// importing the same dump again must not bring the used up secret back
	_, stderr, err = runGjfy(strings.NewReader(dump), "db", "import", "--admin-socket", restarted.socket)
	if err != nil || stderr != "imported 0 secrets, skipped 1\n" {
		t.Errorf("second db import: got %q, %v", stderr, err)
	}
	if status, _ := restarted.getSecret(t, created.Id); status != http.StatusNotFound {
		t.Errorf("used up secret is retrievable again after second import")
	}
}
