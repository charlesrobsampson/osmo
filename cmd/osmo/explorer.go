package main

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// openExplorer lists the current directory and reads what is picked, coming
// back to the list each time the reader quits, until the list is quit.
func openExplorer(cfg config.Config, env environment) error {
	root, err := env.getwd()
	if err != nil {
		return fmt.Errorf("cannot find the current directory: %w", err)
	}
	color, altScreen := screenCaps(cfg, env.getenv)
	for {
		input, closeInput, err := env.keys()
		if err != nil {
			return err
		}
		var picked string
		err = env.start(tui.NewExplorer(tui.ExplorerOptions{
			Root:      root,
			Store:     env.store,
			Opener:    env.opener,
			Color:     color,
			AltScreen: altScreen,
			Done: func(path string) tea.Cmd {
				picked = path
				return tea.Quit
			},
		}), input)
		closeInput()
		if err != nil || picked == "" {
			return err
		}
		if err := openReader(source{kind: fromFile, path: picked}, cfg, env); err != nil {
			return err
		}
	}
}
