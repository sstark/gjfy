package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/spf13/cobra"
	"github.com/sstark/gjfy/httpio"
)

const (
	// The host part is ignored, requests always go to the admin socket.
	adminURL     = "http://gjfy"
	adminTimeout = time.Minute
)

var fDbAdminSocket string

func init() {
	rootCmd.AddCommand(dbCmd)
	dbCmd.AddCommand(dbExportCmd, dbImportCmd)
	dbCmd.PersistentFlags().StringVar(&fDbAdminSocket, "admin-socket", "", "Admin socket of the running gjfy server")
	dbCmd.MarkPersistentFlagRequired("admin-socket")
}

var dbCmd = &cobra.Command{
	Use:   "db",
	Short: "Export or import the secrets of a running gjfy server",
	Long: `
The db subcommands move secrets between gjfy server processes, so the
server can be restarted without losing them. They talk to the server
through its admin socket, which must be enabled with
'gjfy server --admin-socket <path>'.

The export contains all secrets in plain text. Avoid writing it to disk,
for example:

    data=$(gjfy db export --admin-socket /run/gjfy/admin.sock)
    systemctl restart gjfy
    printf '%s' "$data" | gjfy db import --admin-socket /run/gjfy/admin.sock

An export is a snapshot: importing an older export into a fresh server makes
secrets that were used up since then available again. Always import the most
recent export.`,
}

var dbExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Write all secrets of the running server to stdout as JSON",
	Args:  cobra.NoArgs,
	// errors are printed by Execute, they are not usage errors
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return dbExport(fDbAdminSocket, cmd.OutOrStdout())
	},
}

var dbImportCmd = &cobra.Command{
	Use:           "import",
	Short:         "Read exported secrets from stdin and add them to the running server",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return dbImport(fDbAdminSocket, cmd.InOrStdin(), cmd.ErrOrStderr())
	},
}

func adminClient(socket string) *http.Client {
	return &http.Client{
		Timeout: adminTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", socket)
			},
		},
	}
}

// responseError turns an error reply of the admin socket into an error.
func responseError(resp *http.Response) error {
	var e struct {
		Error string `json:"error"`
	}
	if json.NewDecoder(resp.Body).Decode(&e) != nil || e.Error == "" {
		e.Error = resp.Status
	}
	return fmt.Errorf("server: %s", e.Error)
}

func dbExport(socket string, out io.Writer) error {
	resp, err := adminClient(socket).Get(adminURL + httpio.AdminExport)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return responseError(resp)
	}
	_, err = io.Copy(out, resp.Body)
	return err
}

func dbImport(socket string, in io.Reader, out io.Writer) error {
	resp, err := adminClient(socket).Post(adminURL+httpio.AdminImport, "application/json", in)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return responseError(resp)
	}
	var result httpio.ImportResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	fmt.Fprintf(out, "imported %d secrets, skipped %d\n", result.Added, result.Skipped)
	return nil
}
