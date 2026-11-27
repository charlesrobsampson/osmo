package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/keys"
)

// runConfigCommand runs the first argument as a subcommand: init, config or
// colors. handled is false
// when it is a path or a flag, which the reader deals with.
func runConfigCommand(args []string, stdout, stderr io.Writer, env environment) (code int, handled bool) {
	if len(args) > 0 && args[0] == "colors" {
		return runColors(args[1:], stdout, stderr, env), true
	}
	if len(args) == 0 || (args[0] != "init" && args[0] != "config") {
		return 0, false
	}
	if (args[0] == "init" && len(args) != 1) || (args[0] == "config" && (len(args) != 2 || args[1] != "check")) {
		fmt.Fprintln(stderr, "osmo: want: osmo init, or osmo config check")
		usage(stderr)
		return 2, true
	}
	path, err := env.configPath()
	if err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1, true
	}
	if args[0] == "init" {
		switch err := config.Init(path); {
		case errors.Is(err, config.ErrExists):
			fmt.Fprintf(stderr, "osmo: %s already exists; not overwriting it\n", path)
			return 1, true
		case err != nil:
			fmt.Fprintf(stderr, "osmo: %v\n", err)
			return 1, true
		}
		fmt.Fprintf(stdout, "wrote %s\n", path)
		return 0, true
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(stdout, "no config file at %s; the defaults are in use (osmo init writes one)\n", path)
		return 0, true
	}
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1, true
	}
	if _, err := keys.FromConfig(cfg.KeyBindings()); err != nil {
		fmt.Fprintf(stderr, "osmo: %s: keys: %v\n", path, err)
		return 1, true
	}
	fmt.Fprintf(stdout, "%s: ok\n", path)
	return 0, true
}
