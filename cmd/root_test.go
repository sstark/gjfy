package cmd

import (
	"reflect"
	"testing"
)

func TestLongFlagNames(t *testing.T) {
	names := longFlagNames(rootCmd)
	for _, n := range []string{"listen", "urlbase", "tls", "notify", "allow-anonymous", "help"} {
		if !names[n] {
			t.Errorf("long flag %q not found", n)
		}
	}
	for _, n := range []string{"l", "u", "s", "n", "a", "h"} {
		if names[n] {
			t.Errorf("shorthand %q must not be treated as long flag", n)
		}
	}
}

func TestNormalizeArgs(t *testing.T) {
	names := longFlagNames(rootCmd)
	tests := []struct {
		in, want, rewritten []string
	}{
		{
			[]string{"server", "-listen", ":1234", "-urlbase=https://x.org", "-tls", "-notify"},
			[]string{"server", "--listen", ":1234", "--urlbase=https://x.org", "--tls", "--notify"},
			[]string{"-listen", "-urlbase=https://x.org", "-tls", "-notify"},
		},
		{
			// POSIX style and shorthands are left alone
			[]string{"server", "--listen", ":1234", "-l", ":1", "-sn", "-u", "x"},
			[]string{"server", "--listen", ":1234", "-l", ":1", "-sn", "-u", "x"},
			nil,
		},
		{
			// nothing after "--" is touched
			[]string{"server", "--", "-listen"},
			[]string{"server", "--", "-listen"},
			nil,
		},
		{
			// unknown single-dash words are left for pflag to judge
			[]string{"server", "-foo"},
			[]string{"server", "-foo"},
			nil,
		},
	}
	for _, tt := range tests {
		got, rw := normalizeArgs(tt.in, names)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("normalizeArgs(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if !reflect.DeepEqual(rw, tt.rewritten) {
			t.Errorf("normalizeArgs(%q) rewrote %q, want %q", tt.in, rw, tt.rewritten)
		}
	}
}
