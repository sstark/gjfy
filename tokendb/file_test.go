package tokendb

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sstark/gjfy/store"
)

// authorized reports whether token is accepted by f.
func authorized(f *File, token string) bool {
	return f.IsAuthorized(&store.StoreEntry{AuthToken: token})
}

func writeDB(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func dbWith(token string) string {
	return `[{"token": "` + token + `", "email": "test@example.org"}]`
}

func newTestFile(t *testing.T) (*File, string) {
	t.Helper()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	path := filepath.Join(t.TempDir(), AuthFileName)
	writeDB(t, path, dbWith("first"))
	return NewFile(func() string {
		if _, err := os.Stat(path); err != nil {
			return ""
		}
		return path
	}), path
}

func TestFile_ReloadsWhenChanged(t *testing.T) {
	f, path := newTestFile(t)
	if !authorized(f, "first") {
		t.Fatal("token not accepted")
	}
	writeDB(t, path, dbWith("second1"))
	if authorized(f, "first") || !authorized(f, "second1") {
		t.Errorf("change written in place not picked up")
	}
	// replacing the file, like editors and atomic writes do
	tmp := path + ".tmp"
	writeDB(t, tmp, dbWith("third12"))
	os.Rename(tmp, path)
	if authorized(f, "second1") || !authorized(f, "third12") {
		t.Errorf("replaced file not picked up")
	}
}

func TestFile_KeepsTokensOfInvalidFile(t *testing.T) {
	for label, content := range map[string]string{
		"broken json":   `[{"token": "x", "email"`,
		"empty file":    ``,
		"missing email": `[{"token": "x"}]`,
	} {
		t.Run(label, func(t *testing.T) {
			f, path := newTestFile(t)
			writeDB(t, path, content)
			if !authorized(f, "first") {
				t.Errorf("previous token not kept")
			}
			// fixing the file makes it work again
			writeDB(t, path, dbWith("fixed"))
			if !authorized(f, "fixed") {
				t.Errorf("fixed file not picked up")
			}
		})
	}
}

func TestFile_RemovedFile(t *testing.T) {
	f, path := newTestFile(t)
	os.Remove(path)
	if authorized(f, "first") {
		t.Errorf("token still accepted after auth.db was removed")
	}
	writeDB(t, path, dbWith("back"))
	if !authorized(f, "back") {
		t.Errorf("recreated file not picked up")
	}
}

func TestFile_NoFile(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	f := NewFile(func() string { return "" })
	if authorized(f, "") || authorized(f, "x") || f.Tokens() != nil {
		t.Errorf("tokens without auth.db")
	}
}

// A change of the same size with the old modification time, as two quick
// changes can have, must be noticed.
func TestFile_SameSizeAndTime(t *testing.T) {
	f, path := newTestFile(t)
	info, _ := os.Stat(path)
	writeDB(t, path, dbWith("other"))
	os.Chtimes(path, info.ModTime(), info.ModTime())
	if authorized(f, "first") || !authorized(f, "other") {
		t.Errorf("change with same size and time not picked up")
	}
}

func TestFile_Reload(t *testing.T) {
	f, path := newTestFile(t)
	writeDB(t, path, dbWith("other"))
	f.Reload()
	if tokens := f.Tokens(); len(tokens) != 1 || tokens[0].Token != "other" {
		t.Errorf("Reload did not read the file: %v", tokens)
	}
}

// An unreadable file keeps the previous tokens, like an invalid one.
func TestFile_Unreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read any file")
	}
	f, path := newTestFile(t)
	os.Chmod(path, 0)
	if !authorized(f, "first") {
		t.Errorf("previous token not kept")
	}
}

// Changing the file while tokens are checked must be free of data races
// (run with -race).
func TestFile_Concurrent(t *testing.T) {
	f, path := newTestFile(t)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				authorized(f, "first")
				f.Tokens()
			}
		}()
	}
	for i := 0; i < 50; i++ {
		writeDB(t, path, dbWith("first"+string(rune('a'+i%26))))
		if i%10 == 0 {
			f.Reload()
		}
		time.Sleep(time.Millisecond)
	}
	wg.Wait()
}

func TestParseTokenDB(t *testing.T) {
	for content, ok := range map[string]bool{
		dbWith("x"):                     true,
		`[]`:                            true,
		`bla`:                           false,
		`[{"email": "a@example.org"}]`:  false,
		`[{"token": "x", "email": ""}]`: false,
	} {
		if _, err := ParseTokenDB([]byte(content)); (err == nil) != ok {
			t.Errorf("ParseTokenDB(%s): got error %v", content, err)
		}
	}
}
