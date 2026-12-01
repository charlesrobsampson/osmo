package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/block/caps"
	"github.com/charlesrobsampson/osmo/internal/clip"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tty"
)

// environment is what the reader needs from the outside world.
type environment struct {
	getenv     func(string) string
	home       func() (string, error)                   // the home directory; nil means there is none
	getwd      func() (string, error)                   // the directory bare osmo lists; nil means none, and bare osmo does nothing
	isTerminal func() bool                              // standard output is a terminal
	stdin      io.Reader                                // where piped text comes from
	stdinData  func() bool                              // stdin is a pipe or file, not a terminal; nil means no
	keyboard   func() (io.Reader, error)                // where keys come from; nil reader means stdin
	start      func(m tea.Model, input io.Reader) error // input nil means stdin
	store      *state.Store                             // where resume positions live; nil keeps none
	copy       func(text string) error                  // the clipboard; nil turns copying off
	caps       func() caps.Caps                         // what the terminal draws; nil means plain text
	opener     block.Opener                             // opens an image in the system viewer; nil means none
	clock      timing.Clock                             // times the polling of a followed file; nil is the real clock
	zone       *time.Location                           // the zone turn times are shown in; nil is the local zone
	noConfig   bool                                     // --no-config: this run does not own the config file
	format     string                                   // --format: how a followed conversation is read; empty is auto
	edit       func(edit.Request) tea.Cmd               // opens the editor for a reply; nil runs the person's own
	role       string                                   // --role: the role of a reply; empty is reply.role from the config
	converse   *converseSpec                            // set by osmo converse: the other side of the conversation
	sendClock  timing.Clock                             // times the sending of replies in osmo converse; nil is the real clock
	run        converse.Run                             // runs the send command of osmo converse; nil runs it for real
	agent      converse.Start                           // starts the agent of osmo converse --lines; nil starts it for real
}

func systemEnv() environment {
	return environment{
		store:      state.DefaultStore(),
		clock:      timing.RealClock{},
		getenv:     os.Getenv,
		home:       os.UserHomeDir,
		getwd:      os.Getwd,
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

// screenCaps is termCaps unless the config file says always or never.
func screenCaps(cfg config.Config, getenv func(string) string) (color, altScreen bool) {
	color, altScreen = termCaps(getenv)
	force := func(setting string, auto bool) bool {
		switch setting {
		case "always":
			return true
		case "never":
			return false
		}
		return auto
	}
	return force(cfg.Color, color), force(cfg.AltScreen, altScreen)
}

// configPath is where the config file would be. Without a home directory
// and without XDG_CONFIG_HOME it is an error.
func (e environment) configPath() (string, error) {
	home := e.home
	if home == nil {
		// An empty home makes config.Path fail with its own message, the same one a failing home gives.
		home = func() (string, error) { return "", nil }
	}
	return config.Path(e.getenv, home)
}

// loadConfig reads the config file. No file, and no place to keep one, are the
// defaults: the reader has to work in a bare container or shell.
func loadConfig(env environment) (config.Config, error) {
	path, err := env.configPath()
	if err != nil {
		return config.Default(), nil
	}
	return config.Load(path)
}
