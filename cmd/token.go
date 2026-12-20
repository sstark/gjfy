package cmd

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/sstark/gjfy/fileio"
	"github.com/sstark/gjfy/misc"
	"github.com/sstark/gjfy/tokendb"
)

var fTokenAuthDB string

func init() {
	rootCmd.AddCommand(tokenCmd)
	tokenCmd.AddCommand(tokenAddCmd, tokenResetCmd, tokenDeleteCmd, tokenListCmd)
	tokenCmd.PersistentFlags().StringVar(&fTokenAuthDB, "auth-db", "",
		"auth.db to change (default: ./auth.db or /etc/gjfy/auth.db, like gjfy server)")
	for _, c := range tokenCmd.Commands() {
		// errors are printed by Execute, they are not usage errors
		c.SilenceUsage = true
		c.SilenceErrors = true
	}
}

var tokenCmd = &cobra.Command{
	Use:   "token",
	Short: "Manage the auth tokens in auth.db",
	Long: `
The token subcommands change auth.db, which holds the tokens that may
create secrets through the public API. A running gjfy server picks up the
changes by itself.

Without --auth-db, auth.db is looked up like gjfy server does: in the
current directory first, then in /etc/gjfy. So run the commands from the
working directory of the server, or give the path.

The file is changed in place, so it keeps its owner and permissions, and
changes are also seen through a docker bind mount.`,
}

var tokenAddCmd = &cobra.Command{
	Use:   "add <email>",
	Short: "Add a user and print their new token",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		email := args[0]
		if err := misc.CheckEmail(email); err != nil {
			return err
		}
		token, err := newToken()
		if err != nil {
			return err
		}
		err = changeAuthDB(cmd, true, func(entries []map[string]any) ([]map[string]any, string, error) {
			if len(findEmail(entries, email)) > 0 {
				return nil, "", fmt.Errorf("%s already has a token, use 'gjfy token reset' to replace it", email)
			}
			return append(entries, map[string]any{"token": token, "email": email}), "added token for " + email + " to", nil
		})
		return printToken(cmd, token, err)
	},
}

var tokenResetCmd = &cobra.Command{
	Use:   "reset <email>",
	Short: "Replace the token of a user and print the new one",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		email := args[0]
		token, err := newToken()
		if err != nil {
			return err
		}
		err = changeAuthDB(cmd, false, func(entries []map[string]any) ([]map[string]any, string, error) {
			found := findEmail(entries, email)
			if len(found) == 0 {
				return nil, "", fmt.Errorf("no token for %s", email)
			}
			// afterwards the user has exactly one token
			entries[found[0]]["token"] = token
			return removeEntries(entries, found[1:]), "replaced token for " + email + " in", nil
		})
		return printToken(cmd, token, err)
	},
}

var tokenDeleteCmd = &cobra.Command{
	Use:   "delete <email>",
	Short: "Remove a user and their token",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		email := args[0]
		return changeAuthDB(cmd, false, func(entries []map[string]any) ([]map[string]any, string, error) {
			found := findEmail(entries, email)
			if len(found) == 0 {
				return nil, "", fmt.Errorf("no token for %s", email)
			}
			return removeEntries(entries, found), "deleted token for " + email + " from", nil
		})
	},
}

var tokenListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the users in auth.db, without their tokens",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := authDBPath(false)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tokens, err := tokendb.ParseTokenDB(b)
		if err != nil {
			return fmt.Errorf("%s is invalid: %w", path, err)
		}
		for _, t := range tokens {
			fmt.Fprintln(cmd.OutOrStdout(), t.Email)
		}
		return nil
	},
}

// printToken prints token, unless err shows it was not stored.
func printToken(cmd *cobra.Command, token string, err error) error {
	if err == nil {
		fmt.Fprintln(cmd.OutOrStdout(), token)
	}
	return err
}

// newToken returns a new random auth token.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// findEmail returns the indexes of the entries for email.
func findEmail(entries []map[string]any, email string) []int {
	var found []int
	for i, e := range entries {
		if s, _ := e["email"].(string); strings.EqualFold(s, email) {
			found = append(found, i)
		}
	}
	return found
}

// removeEntries returns entries without the ones at the given indexes.
func removeEntries(entries []map[string]any, indexes []int) []map[string]any {
	remove := map[int]bool{}
	for _, i := range indexes {
		remove[i] = true
	}
	kept := []map[string]any{}
	for i, e := range entries {
		if !remove[i] {
			kept = append(kept, e)
		}
	}
	return kept
}

// authDBPath returns the auth.db to work on. With create, a file given by
// --auth-db does not need to exist yet.
func authDBPath(create bool) (string, error) {
	if fTokenAuthDB != "" {
		if _, err := os.Stat(fTokenAuthDB); err != nil && !(create && errors.Is(err, os.ErrNotExist)) {
			return "", err
		}
		return fTokenAuthDB, nil
	}
	if path := fileio.LocateFile(tokendb.AuthFileName); path != "" {
		return path, nil
	}
	return "", fmt.Errorf("no %s in the current directory or in /etc/gjfy, use --auth-db <path> (also to create a new one)", tokendb.AuthFileName)
}

// changeAuthDB applies change to the entries of auth.db and reports what was
// done on stderr. change returns the new entries and a description, which
// is followed by the path.
func changeAuthDB(cmd *cobra.Command, create bool, change func([]map[string]any) ([]map[string]any, string, error)) error {
	path, err := authDBPath(create)
	if err != nil {
		return err
	}
	_, statErr := os.Stat(path)
	created := errors.Is(statErr, os.ErrNotExist)
	desc, err := editAuthDB(path, create, change)
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), desc, path)
	if created {
		fmt.Fprintf(cmd.ErrOrStderr(), "created %s, make sure the user gjfy runs as can read it\n", path)
	}
	return nil
}

// editAuthDB changes the auth.db at path in place, holding a lock on it, so
// it keeps its owner and permissions and concurrent changes are not lost.
// Fields of the entries that gjfy does not know are kept.
func editAuthDB(path string, create bool, change func([]map[string]any) ([]map[string]any, string, error)) (string, error) {
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if errors.Is(err, syscall.EROFS) {
		return "", fmt.Errorf("%s is read-only, if it is mounted into a container, mount it writable or change it on the host", path)
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := lockFile(f); err != nil {
		return "", err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	entries := []map[string]any{}
	if len(bytes.TrimSpace(b)) > 0 {
		if _, err := tokendb.ParseTokenDB(b); err != nil {
			return "", fmt.Errorf("%s is invalid, fix it first: %w", path, err)
		}
		if err := json.Unmarshal(b, &entries); err != nil {
			return "", err
		}
	}
	entries, desc, err := change(entries)
	if err != nil {
		return "", err
	}
	out, err := json.MarshalIndent(entries, "", "    ")
	if err != nil {
		return "", err
	}
	out = append(out, '\n')
	if _, err := tokendb.ParseTokenDB(out); err != nil {
		return "", fmt.Errorf("refusing to write an invalid %s: %w", path, err)
	}
	// Writing before truncating means a reader never sees an empty file,
	// at worst an invalid one, for which gjfy keeps the previous tokens.
	if _, err := f.WriteAt(out, 0); err != nil {
		return "", err
	}
	if err := f.Truncate(int64(len(out))); err != nil {
		return "", err
	}
	return desc, f.Sync()
}
