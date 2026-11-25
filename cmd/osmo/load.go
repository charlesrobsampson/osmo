package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/tty"
)

// environment is what the reader needs from the outside world.
type environment struct {
	getenv     func(string) string
	isTerminal func() bool
	start      func(m tea.Model) error
	store      *state.Store // where resume positions live; nil keeps none
}

func systemEnv() environment {
	return environment{
		store:  state.DefaultStore(),
		getenv: os.Getenv,
		isTerminal: func() bool {
			return tty.IsTerminal(os.Stdin) && tty.IsTerminal(os.Stdout)
		},
		start: func(m tea.Model) error {
			_, err := tea.NewProgram(m).Run()
			return err
		},
	}
}

// termCaps decides from the environment whether to use color and the alternate
// screen. An unset or dumb TERM gets neither, and NO_COLOR (set and not empty)
// turns color off; the screen is then plain text with the same layout.
func termCaps(getenv func(string) string) (color, altScreen bool) {
	term := getenv("TERM")
	if term == "" || term == "dumb" {
		return false, false
	}
	return getenv("NO_COLOR") == "", true
}

// loadDocument reads path: Markdown for .md and .markdown, plain text otherwise.
func loadDocument(path string) (*doc.Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return doc.ParseMarkdown(f)
	}
	return doc.ParseText(f)
}
