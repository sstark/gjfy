package cmd

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sstark/gjfy/tokendb"
)

var testAuth = tokendb.MakeTokenDB([]byte(`[{"token": "footoken", "email": "test@example.org"}]`))

// linkID returns the id of a one time link printed by secret add.
func linkID(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Query().Get("id") == "" {
		t.Fatalf("not a one time link: %q", link)
	}
	return u.Query().Get("id")
}

func TestSecretAddAdminSocket(t *testing.T) {
	g := startInstance(t, &testAuth)
	out, _, err := runGjfy(strings.NewReader("hunter2\n"),
		"secret", "add", "--admin-socket", g.socket, "--max-clicks", "2", "--valid-for", "3")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, g.api.URL+"/g?id=") {
		t.Errorf("printed %q, wanted a link to %s", out, g.api.URL)
	}
	id := linkID(t, out)
	for i := 0; i < 2; i++ {
		// the trailing newline from stdin is not part of the secret
		if status, e := g.getSecret(t, id); status != http.StatusOK || e.Secret != "hunter2" || e.ValidFor != 3 || e.AuthToken != "" {
			t.Errorf("click %d: got %v, %v", i+1, status, e)
		}
	}
	if status, _ := g.getSecret(t, id); status != http.StatusNotFound {
		t.Errorf("third click: got status %v, wanted %v", status, http.StatusNotFound)
	}
}

func TestSecretAddAdminSocketEmail(t *testing.T) {
	g := startInstance(t, &testAuth)
	out, _, err := runGjfy(strings.NewReader("hunter2"), "secret", "add", "--admin-socket", g.socket, "--email", "a@example.org")
	if err != nil {
		t.Fatal(err)
	}
	if _, e := g.getSecret(t, linkID(t, out)); e.AuthToken != "a@example.org" {
		t.Errorf("got owner %q, wanted a@example.org", e.AuthToken)
	}
	_, _, err = runGjfy(strings.NewReader("hunter2"), "secret", "add", "--admin-socket", g.socket, "--email", "-oX")
	if err == nil || err.Error() != "server: email must be a plain email address" {
		t.Errorf("got %v, wanted invalid email error", err)
	}
}

func TestSecretAddURL(t *testing.T) {
	g := startInstance(t, &testAuth)
	tokenFile := filepath.Join(t.TempDir(), "token")
	os.WriteFile(tokenFile, []byte("footoken\n"), 0o600)
	tests := map[string]struct {
		env  map[string]string
		args []string
	}{
		"token from env":  {map[string]string{"GJFY_TOKEN": "footoken"}, []string{"--url", g.api.URL}},
		"token from file": {nil, []string{"--url", g.api.URL + "/", "--token-file", tokenFile}},
		"url from env":    {map[string]string{"GJFY_TOKEN": "footoken", "GJFY_URL": g.api.URL}, nil},
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			t.Setenv("GJFY_TOKEN", "")
			t.Setenv("GJFY_URL", "")
			for k, v := range test.env {
				t.Setenv(k, v)
			}
			out, stderr, err := runGjfy(strings.NewReader("hunter2\n"), append([]string{"secret", "add"}, test.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if stderr != "" {
				t.Errorf("unexpected output on stderr: %q", stderr)
			}
			status, e := g.getSecret(t, linkID(t, out))
			if status != http.StatusOK || e.Secret != "hunter2" || e.AuthToken != "test@example.org" {
				t.Errorf("got %v, %v", status, e)
			}
		})
	}
}

func TestSecretAddErrors(t *testing.T) {
	g := startInstance(t, &testAuth)
	t.Setenv("GJFY_URL", "")
	tests := map[string]struct {
		token, stdin string
		args         []string
		err          string
	}{
		"no target":         {"footoken", "s", nil, "one of --url or --admin-socket is required"},
		"both targets":      {"footoken", "s", []string{"--url", g.api.URL, "--admin-socket", g.socket}, "use either --url or --admin-socket, not both"},
		"email with url":    {"footoken", "s", []string{"--url", g.api.URL, "--email", "a@example.org"}, "--email only works with --admin-socket, with --url the email comes from auth.db"},
		"no token":          {"", "s", []string{"--url", g.api.URL}, "no auth token, use --token-file or set GJFY_TOKEN"},
		"wrong token":       {"wrong", "s", []string{"--url", g.api.URL}, "server: unauthorized"},
		"empty secret":      {"footoken", "\n", []string{"--url", g.api.URL}, "the secret is empty"},
		"valid_for too big": {"footoken", "s", []string{"--admin-socket", g.socket, "--valid-for", "400"}, "server: valid_for must be between 1 and 365 days"},
		"secret as arg":     {"footoken", "s", []string{"--admin-socket", g.socket, "hunter2"}, `unknown command "hunter2" for "gjfy secret add"`},
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			t.Setenv("GJFY_TOKEN", test.token)
			_, _, err := runGjfy(strings.NewReader(test.stdin), append([]string{"secret", "add"}, test.args...)...)
			if err == nil || err.Error() != test.err {
				t.Errorf("got error %v, wanted %q", err, test.err)
			}
		})
	}
}

func TestInsecureURL(t *testing.T) {
	for u, want := range map[string]bool{
		"http://gjfy.example.org":  true,
		"http://192.0.2.1:9154":    true,
		"https://gjfy.example.org": false,
		"http://localhost:9154":    false,
		"http://127.0.0.1:9154":    false,
		"http://[::1]:9154":        false,
	} {
		if got := insecureURL(u); got != want {
			t.Errorf("insecureURL(%q) = %v, wanted %v", u, got, want)
		}
	}
}

func TestSecretAddInsecureWarning(t *testing.T) {
	t.Setenv("GJFY_TOKEN", "footoken")
	// the empty secret stops it before connecting, only the warning matters
	_, stderr, _ := runGjfy(strings.NewReader(""), "secret", "add", "--url", "http://192.0.2.1:1")
	if !strings.HasPrefix(stderr, "warning: http://192.0.2.1:1 is not encrypted") {
		t.Errorf("got %q, wanted warning about unencrypted url", stderr)
	}
}
