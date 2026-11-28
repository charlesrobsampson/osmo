package main

import (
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
	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("cache directory: %w", err)
	}
	_, err = tea.NewProgram(newHost(files, reader.DirStore(filepath.Join(cache, "osmo-example-host")))).Run()
	return err
}
