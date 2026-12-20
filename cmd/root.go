package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	Version string
)

var rootCmd = &cobra.Command{
	Use:     "gjfy",
	Short:   "gjfy one-time links",
	Version: Version,
	Long: `
gjfy is a web service and tool for creating and providing one-time clickable links`,
}

// longFlagNames returns the names of all long flags (more than one
// character) defined on cmd and its subcommands.
func longFlagNames(cmd *cobra.Command) map[string]bool {
	names := map[string]bool{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		c.InitDefaultHelpFlag()
		c.InitDefaultVersionFlag()
		add := func(f *pflag.Flag) {
			if len(f.Name) > 1 {
				names[f.Name] = true
			}
		}
		c.Flags().VisitAll(add)
		c.PersistentFlags().VisitAll(add)
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(cmd)
	return names
}

// normalizeArgs rewrites gjfy <=1.2 style single-dash long options
// (e.g. "-listen") to the POSIX style "--listen". Without this, pflag
// would read "-listen" as the shorthand "-l" with the value "isten".
// It returns the rewritten arguments and the options that were rewritten.
func normalizeArgs(args []string, longNames map[string]bool) ([]string, []string) {
	out := make([]string, 0, len(args))
	var rewritten []string
	for i, a := range args {
		if a == "--" {
			out = append(out, args[i:]...)
			break
		}
		if len(a) > 2 && a[0] == '-' && a[1] != '-' {
			name, _, _ := strings.Cut(a[1:], "=")
			if longNames[name] {
				rewritten = append(rewritten, a)
				a = "-" + a
			}
		}
		out = append(out, a)
	}
	return out, rewritten
}

func Execute() {
	args, rewritten := normalizeArgs(os.Args[1:], longFlagNames(rootCmd))
	for _, a := range rewritten {
		fmt.Fprintf(os.Stderr, "warning: single-dash option %q is deprecated, use \"-%s\"\n", a, a)
	}
	rootCmd.SetArgs(args)
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
