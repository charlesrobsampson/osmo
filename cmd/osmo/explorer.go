package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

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
	// One tree for every visit, so coming back from the reader finds the
	// folders still open and the cursor on the file that was read.
	tree := explorer.New(os.DirFS(root), explorer.ShowText)
	for {
		picked, err := pickFile(root, tree, false, cfg, env)
		if err != nil || picked == "" {
			return err
		}
		if err := openReader(source{kind: fromFile, path: picked}, cfg, env); err != nil {
			return err
		}
	}
}

// pickFile shows the tree until a text file is picked and returns its path. It
// returns "" when the explorer is quit, or, with fromReader, when it goes back
// to the reader it was opened from.
func pickFile(root string, tree *explorer.Tree, fromReader bool, cfg config.Config, env environment) (string, error) {
	input, closeInput, err := env.keys()
	if err != nil {
		return "", err
	}
	defer closeInput()
	color, altScreen := screenCaps(cfg, env.getenv)
	var picked string
	opts := tui.ExplorerOptions{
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
	}
	if fromReader {
		opts.Back = func() tea.Cmd { return tea.Quit }
	}
	err = env.start(tui.NewExplorer(opts), input)
	return picked, err
}

// exploreFrom shows the folder of the document being read, with that document
// selected, and returns the file picked, or "" to go back to the document.
func exploreFrom(document string, cfg config.Config, env environment) (string, error) {
	dir := filepath.Dir(document)
	tree := explorer.New(os.DirFS(dir), explorer.ShowText)
	if i := slices.IndexFunc(tree.Rows(), func(r explorer.Row) bool { return r.Path == filepath.Base(document) }); i >= 0 {
		tree.Move(i - tree.Cursor())
	}
	return pickFile(dir, tree, true, cfg, env)
}
