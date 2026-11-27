package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/block/caps"
	"github.com/charlesrobsampson/osmo/internal/clip"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/tty"
)

// environment is what the reader needs from the outside world.
type environment struct {
	getenv     func(string) string
	home       func() (string, error)                   // the home directory; nil means the system's
	isTerminal func() bool                              // standard output is a terminal
	stdin      io.Reader                                // where piped text comes from
	stdinData  func() bool                              // stdin is a pipe or file, not a terminal; nil means no
	keyboard   func() (io.Reader, error)                // where keys come from; nil reader means stdin
	start      func(m tea.Model, input io.Reader) error // input nil means stdin
	store      *state.Store                             // where resume positions live; nil keeps none
	copy       func(text string) error                  // the clipboard; nil turns copying off
	caps       func() caps.Caps                         // what the terminal draws; nil means plain text
	opener     block.Opener                             // opens an image in the system viewer; nil means none
}

func systemEnv() environment {
	return environment{
		store:      state.DefaultStore(),
		getenv:     os.Getenv,
		isTerminal: func() bool { return tty.IsTerminal(os.Stdout) },
		stdin:      os.Stdin,
		stdinData:  stdinHasData,
		keyboard:   systemKeyboard,
		caps:       caps.Detect,
		opener:     block.SystemOpener(runtime.GOOS, os.Getenv, exec.LookPath),
		copy: func(text string) error {
			_, err := clip.Copy(text)
			return err
		},
		start: func(m tea.Model, input io.Reader) error {
			var opts []tea.ProgramOption
			if input != nil {
				opts = append(opts, tea.WithInput(input))
			}
			_, err := tea.NewProgram(m, opts...).Run()
			return err
		},
	}
}

// stdinHasData reports whether standard input is a pipe, a socket or a file.
// A terminal and a device such as /dev/null are not input.
func stdinHasData() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0 || info.Mode().IsRegular()
}

// systemKeyboard returns where keys come from: standard input when it is a
// terminal, else the controlling terminal.
func systemKeyboard() (io.Reader, error) {
	if tty.IsTerminal(os.Stdin) {
		return nil, nil
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("the reader needs a terminal for the keyboard, and none is available")
	}
	return f, nil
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
