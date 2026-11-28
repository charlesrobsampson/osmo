package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// libraryFolder is the folder -L lists: the library setting, with a leading ~
// for the home directory.
func libraryFolder(cfg config.Config, env environment) (string, error) {
	lib := cfg.Library
	if lib == "" {
		return "", errors.New(`no library to list: set "library" to a folder in the config file`)
	}
	if rest, ok := strings.CutPrefix(lib, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		if env.home == nil {
			return "", fmt.Errorf("library %s needs a home directory, and there is none", lib)
		}
		home, err := env.home()
		if err != nil || home == "" {
			return "", fmt.Errorf("library %s needs a home directory, and there is none", lib)
		}
		lib = filepath.Join(home, rest)
	}
	if info, err := os.Stat(lib); err != nil || !info.IsDir() {
		return "", fmt.Errorf("the library %s is not a folder you can list", lib)
	}
	return lib, nil
}

// openExplorer lists root, or the current directory when root is empty, and
// reads what is picked, coming back to the list each time the reader quits,
// until the list is quit.
func openExplorer(cfg config.Config, env environment, root string) error {
	var err error
	if root == "" {
		root, err = env.getwd()
	} else {
		root, err = filepath.Abs(root)
	}
	if err != nil {
		return fmt.Errorf("cannot find the folder to list: %w", err)
	}
	if _, err := os.ReadDir(root); err != nil {
		return fmt.Errorf("cannot list %s: %w", root, err)
	}
	// One tree for every visit, so coming back from the reader finds the
	// folders still open and the cursor on the file that was read.
	tree := explorer.New(os.DirFS(root), explorer.ShowText)
	for {
		picked, upRoot, err := pickFile(root, tree, false, cfg, env)
		root = upRoot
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
// to the reader it was opened from. It also returns the folder the tree ended
// up listing, which is not root when the user went up.
func pickFile(root string, tree *explorer.Tree, fromReader bool, cfg config.Config, env environment) (string, string, error) {
	input, closeInput, err := env.keys()
	if err != nil {
		return "", root, err
	}
	defer closeInput()
	color, altScreen := screenCaps(cfg, env.getenv)
	var picked string
	opts := tui.ExplorerOptions{
		Root:   root,
		Tree:   tree,
		Store:  env.store,
		Opener: env.opener,
		OpenDir: func(dir string) (fs.FS, error) {
			if _, err := os.ReadDir(dir); err != nil {
				return nil, err
			}
			return os.DirFS(dir), nil
		},
		RootChanged: func(dir string) { root = dir },
		Color:       color,
		AltScreen:   altScreen,
		Done: func(path string) tea.Cmd {
			picked = path
			return tea.Quit
		},
	}
	if fromReader {
		opts.Back = func() tea.Cmd { return tea.Quit }
	}
	err = env.start(tui.NewExplorer(opts), input)
	return picked, root, err
}
