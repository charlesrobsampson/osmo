package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/explorer"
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
	// One tree for every visit, so coming back from the reader finds the
	// folders still open and the cursor on the file that was read.
	tree := explorer.New(os.DirFS(root), explorer.ShowText)
	for {
		input, closeInput, err := env.keys()
		if err != nil {
			return err
		}
		var picked string
		err = env.start(tui.NewExplorer(tui.ExplorerOptions{
			Root:      root,
			Tree:      tree,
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
