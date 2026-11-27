package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/keys"
)

// runKeysCommand runs osmo keys, which lists the keymap in use and any clash.
// handled is false when the first argument is not keys.
func runKeysCommand(args []string, stdout, stderr io.Writer, env environment) (code int, handled bool) {
	if len(args) == 0 || args[0] != "keys" {
		return 0, false
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "osmo: want: osmo keys")
		usage(stderr)
		return 2, true
	}
	home := env.home
	if home == nil {
		home = os.UserHomeDir
	}
	path, err := config.Path(env.getenv, home)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1, true
	}
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1, true
	}
	preset, bind := cfg.KeyBindings()
	bs, err := keys.Merge(preset, bind)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: %s: keys: %v\n", path, err)
		return 1, true
	}
	source := path
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		source = "no config file at " + path + "; the defaults"
	}
	fmt.Fprintf(stdout, "preset: %s\nfrom: %s\n", preset, source)
	for _, f := range keys.Registered() {
		fmt.Fprintf(stdout, "\n%s\n", f.Name)
		var actions []keys.Action
		for _, b := range f.Bindings {
			if !slices.Contains(actions, b.Action) {
				actions = append(actions, b.Action)
			}
		}
		for _, a := range actions {
			var seqs []string
			for _, b := range bs {
				if b.Action == a {
					seqs = append(seqs, b.Seq)
				}
			}
			fmt.Fprintf(stdout, "  %s  %s\n", cmp.Or(strings.Join(seqs, ", "), "(unbound)"), a)
		}
	}
	clashes := keys.Check(bs)
	for _, c := range clashes {
		fmt.Fprintf(stderr, "osmo: %s: keys: %s\n", path, c)
	}
	if len(clashes) > 0 {
		return 1, true
	}
	return 0, true
}
