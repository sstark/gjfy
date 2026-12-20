package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/sstark/gjfy/httpio"
	"github.com/sstark/gjfy/store"
	"golang.org/x/term"
)

var (
	fSecretURL         string
	fSecretAdminSocket string
	fSecretTokenFile   string
	fSecretEmail       string
	fSecretMaxClicks   int
	fSecretValidFor    int
)

func init() {
	rootCmd.AddCommand(secretCmd)
	secretCmd.AddCommand(secretAddCmd)
	f := secretAddCmd.Flags()
	f.StringVar(&fSecretURL, "url", "", "Base URL of the gjfy server (default $GJFY_URL)")
	f.StringVar(&fSecretAdminSocket, "admin-socket", "", "Admin socket of a gjfy server on this host, instead of --url")
	f.StringVar(&fSecretTokenFile, "token-file", "", "File containing the auth token (default $GJFY_TOKEN)")
	f.StringVar(&fSecretEmail, "email", "", "Address for click notifications (only with --admin-socket)")
	f.IntVarP(&fSecretMaxClicks, "max-clicks", "c", 0, "Number of times the secret can be retrieved (server default: 1)")
	f.IntVarP(&fSecretValidFor, "valid-for", "d", 0, "Days until the secret expires (server default: 7)")
}

var secretCmd = &cobra.Command{
	Use:   "secret",
	Short: "Manage secrets on a gjfy server",
}

var secretAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add a secret and print its one time link",
	Long: `
Add a secret to a gjfy server and print its one time link. The secret is
read from stdin, or asked for if stdin is a terminal. It is never taken
from the command line, where other users could see it.

Use --url to add the secret through the public API. This needs an auth
token, read from --token-file or $GJFY_TOKEN.

Use --admin-socket on the server host to add the secret through the admin
socket instead. This needs no auth token and no network connection.`,
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		baseURL := fSecretURL
		if baseURL == "" && fSecretAdminSocket == "" {
			baseURL = os.Getenv("GJFY_URL")
		}
		switch {
		case baseURL != "" && fSecretAdminSocket != "":
			return errors.New("use either --url or --admin-socket, not both")
		case baseURL == "" && fSecretAdminSocket == "":
			return errors.New("one of --url or --admin-socket is required")
		case fSecretEmail != "" && fSecretAdminSocket == "":
			return errors.New("--email only works with --admin-socket, with --url the email comes from auth.db")
		}
		ns := httpio.NewSecret{MaxClicks: fSecretMaxClicks, ValidFor: fSecretValidFor}
		var err error
		if fSecretAdminSocket != "" {
			if ns.Secret, err = readSecret(cmd.InOrStdin(), cmd.ErrOrStderr()); err != nil {
				return err
			}
			return addSecret(adminClient(fSecretAdminSocket), adminURL+httpio.AdminNew,
				httpio.AdminNewRequest{NewSecret: ns, Email: fSecretEmail}, cmd.OutOrStdout())
		}
		token, err := readToken(fSecretTokenFile)
		if err != nil {
			return err
		}
		if insecureURL(baseURL) {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s is not encrypted, the token and the secret can be read on the network\n", baseURL)
		}
		if ns.Secret, err = readSecret(cmd.InOrStdin(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		req := struct {
			httpio.NewSecret
			AuthToken string `json:"auth_token"`
		}{ns, token}
		return addSecret(&http.Client{Timeout: adminTimeout}, strings.TrimSuffix(baseURL, "/")+httpio.ApiNew, req, cmd.OutOrStdout())
	},
}

// readToken reads the auth token from file, or from $GJFY_TOKEN if file
// is empty.
func readToken(file string) (string, error) {
	token := os.Getenv("GJFY_TOKEN")
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		token = string(b)
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("no auth token, use --token-file or set GJFY_TOKEN")
	}
	return token, nil
}

// readSecret reads the secret from in, asking for it without echo if in is
// a terminal. A single trailing newline is removed.
func readSecret(in io.Reader, prompt io.Writer) (string, error) {
	var b []byte
	var err error
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(prompt, "Secret: ")
		b, err = term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(prompt)
	} else {
		b, err = io.ReadAll(in)
	}
	if err != nil {
		return "", err
	}
	s := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if s == "" {
		return "", errors.New("the secret is empty")
	}
	return s, nil
}

// insecureURL reports whether secrets sent to u would cross the network
// unencrypted.
func insecureURL(u string) bool {
	parsed, err := url.Parse(u)
	if err != nil || parsed.Scheme != "http" {
		return false
	}
	host := parsed.Hostname()
	if host == "localhost" {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback()
}

// addSecret posts the request to url and prints the link of the new secret.
func addSecret(client *http.Client, url string, req any, out io.Writer) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return responseError(resp)
	}
	var info store.StoreEntryInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return err
	}
	fmt.Fprintln(out, info.Url)
	return nil
}
