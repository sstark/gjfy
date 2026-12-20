package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sstark/gjfy/store"
	"github.com/sstark/gjfy/tokendb"
)

// newAuthDB writes content to a new auth.db and returns its path.
func newAuthDB(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.db")
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

func readAuthDB(t *testing.T, path string) tokendb.TokenDB {
	t.Helper()
	b, _ := os.ReadFile(path)
	db, err := tokendb.ParseTokenDB(b)
	if err != nil {
		t.Fatalf("%s is invalid: %v\n%s", path, err, b)
	}
	return db
}

func TestTokenAdd(t *testing.T) {
	path := newAuthDB(t, `[{"token": "old", "email": "old@example.org"}]`)
	before, _ := os.Stat(path)
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	running := tokendb.NewFile(func() string { return path })

	token, stderr, err := runGjfy(nil, "token", "add", "--auth-db", path, "new@example.org")
	if err != nil {
		t.Fatal(err)
	}
	token = strings.TrimSpace(token)
	if len(token) != 43 {
		t.Errorf("unexpected token %q", token)
	}
	if want := "added token for new@example.org to " + path + "\n"; stderr != want {
		t.Errorf("got %q, wanted %q", stderr, want)
	}
	db := readAuthDB(t, path)
	if len(db) != 2 || db[0].Token != "old" || db[1].Token != token || db[1].Email != "new@example.org" {
		t.Errorf("unexpected auth.db %v", db)
	}
	// changed in place, keeping permissions
	after, _ := os.Stat(path)
	if !os.SameFile(before, after) || after.Mode() != before.Mode() {
		t.Errorf("file was replaced or its mode changed: %v -> %v", before.Mode(), after.Mode())
	}
	// a running server accepts the new token right away
	entry := store.StoreEntry{AuthToken: token}
	if !running.IsAuthorized(&entry) || entry.AuthToken != "new@example.org" {
		t.Errorf("new token not accepted by running server")
	}
}

func TestTokenResetDeleteList(t *testing.T) {
	path := newAuthDB(t, `[
		{"token": "a1", "email": "a@example.org", "comment": "kept"},
		{"token": "b1", "email": "b@example.org"},
		{"token": "a2", "email": "A@example.org"}
	]`)
	token, _, err := runGjfy(nil, "token", "reset", "--auth-db", path, "a@example.org")
	if err != nil {
		t.Fatal(err)
	}
	db := readAuthDB(t, path)
	// both entries of a@example.org became one, with the new token
	if len(db) != 2 || db[0].Token != strings.TrimSpace(token) || db[1].Email != "b@example.org" {
		t.Errorf("unexpected auth.db after reset %v", db)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), `"comment": "kept"`) {
		t.Errorf("unknown field was lost:\n%s", b)
	}

	list, _, err := runGjfy(nil, "token", "list", "--auth-db", path)
	if err != nil || list != "a@example.org\nb@example.org\n" {
		t.Errorf("list: got %q, %v", list, err)
	}
	if strings.Contains(list, "b1") {
		t.Errorf("list shows tokens")
	}

	if _, _, err := runGjfy(nil, "token", "delete", "--auth-db", path, "b@example.org"); err != nil {
		t.Fatal(err)
	}
	if db := readAuthDB(t, path); len(db) != 1 || db[0].Email != "a@example.org" {
		t.Errorf("unexpected auth.db after delete %v", db)
	}
}

func TestTokenErrors(t *testing.T) {
	valid := `[{"token": "a1", "email": "a@example.org"}]`
	tests := map[string]struct {
		content string
		args    []string
		err     string
	}{
		"add existing":     {valid, []string{"add", "A@example.org"}, "A@example.org already has a token, use 'gjfy token reset' to replace it"},
		"add like option":  {valid, []string{"add", "--", "-oX@example.org"}, "email must be a plain email address"},
		"add with name":    {valid, []string{"add", "Joe <j@example.org>"}, "email must be a plain email address"},
		"add no email":     {valid, []string{"add"}, "accepts 1 arg(s), received 0"},
		"reset unknown":    {valid, []string{"reset", "x@example.org"}, "no token for x@example.org"},
		"delete unknown":   {valid, []string{"delete", "x@example.org"}, "no token for x@example.org"},
		"invalid auth.db":  {`[{"token": "a1"}]`, []string{"add", "b@example.org"}, "is invalid, fix it first: email field empty or missing in entry #0"},
		"invalid for list": {`[{`, []string{"list"}, "is invalid: unexpected end of JSON input"},
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			path := newAuthDB(t, test.content)
			args := append([]string{"token"}, test.args[0], "--auth-db", path)
			args = append(args, test.args[1:]...)
			out, _, err := runGjfy(nil, args...)
			if err == nil || !strings.HasSuffix(err.Error(), test.err) {
				t.Errorf("got %v, wanted error ending in %q", err, test.err)
			}
			if out != "" {
				t.Errorf("printed %q despite error", out)
			}
			if b, _ := os.ReadFile(path); string(b) != test.content {
				t.Errorf("auth.db changed despite error:\n%s", b)
			}
		})
	}
}

func TestTokenFindsAuthDB(t *testing.T) {
	if _, err := os.Stat("/etc/gjfy/auth.db"); err == nil {
		t.Skip("/etc/gjfy/auth.db exists on this host")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	_, _, err := runGjfy(nil, "token", "list")
	if err == nil || !strings.HasPrefix(err.Error(), "no auth.db in the current directory or in /etc/gjfy") {
		t.Errorf("got %v, wanted error about missing auth.db", err)
	}
	os.WriteFile(filepath.Join(dir, "auth.db"), []byte(`[]`), 0o600)
	_, stderr, err := runGjfy(nil, "token", "add", "a@example.org")
	if err != nil || stderr != "added token for a@example.org to "+filepath.Join(dir, "auth.db")+"\n" {
		t.Errorf("add with auth.db in current directory: %q, %v", stderr, err)
	}
}

func TestTokenCreatesAuthDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.db")
	if _, _, err := runGjfy(nil, "token", "list", "--auth-db", path); err == nil {
		t.Errorf("list created or accepted a missing auth.db")
	}
	_, stderr, err := runGjfy(nil, "token", "add", "--auth-db", path, "a@example.org")
	if err != nil || !strings.Contains(stderr, "created "+path+", make sure the user gjfy runs as can read it") {
		t.Errorf("add to new auth.db: %q, %v", stderr, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("new auth.db has mode %v", info.Mode().Perm())
	}
	if db := readAuthDB(t, path); len(db) != 1 {
		t.Errorf("unexpected auth.db %v", db)
	}
}

// Concurrent changes must not get lost.
func TestTokenConcurrentEdits(t *testing.T) {
	path := newAuthDB(t, `[]`)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := editAuthDB(path, false, func(e []map[string]any) ([]map[string]any, string, error) {
				return append(e, map[string]any{"token": fmt.Sprint("t", i), "email": fmt.Sprint(i, "@example.org")}), "", nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if db := readAuthDB(t, path); len(db) != 10 {
		b, _ := json.Marshal(db)
		t.Errorf("got %d entries, wanted 10: %s", len(db), b)
	}
}
