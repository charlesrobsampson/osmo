package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/reader"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "host:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("host", flag.ContinueOnError)
	ownStore := flags.Bool("own-store", false, "keep positions in the example's own folder instead of sharing osmo's")
	if err := flags.Parse(args); err != nil {
		return err
	}
	args = flags.Args()
	if len(args) == 0 {
		args = []string{"."}
	}
	var files []string
	for _, a := range args {
		info, err := os.Stat(a)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			files = append(files, a)
			continue
		}
		found, err := filepath.Glob(filepath.Join(a, "*.md"))
		if err != nil {
			return err
		}
		files = append(files, found...)
	}
	slices.Sort(files)

	// A config that cannot be read is reported and the defaults are used, so
	// the reader still opens.
	user, err := reader.UserOptions()
	if err != nil {
		fmt.Fprintln(os.Stderr, "host: using osmo's defaults:", err)
		user = reader.Options{}
	}
	store := reader.UserStore()
	if *ownStore || store == nil {
		cache, err := os.UserCacheDir()
		if err != nil {
			return fmt.Errorf("cache directory: %w", err)
		}
		store = reader.DirStore(filepath.Join(cache, "osmo-example-host"))
	}
	h := newHost(files, store)
	h.user = user
	_, err = tea.NewProgram(h).Run()
	return err
}
