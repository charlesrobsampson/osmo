package explorer

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/state"
)

// Progress is how far a document has been read.
type Progress struct {
	Pos   int // words read, as state saves it
	Words int
}

// Percent is how much has been read, rounded down; 0 for a document with no words.
func (p Progress) Percent() int {
	if p.Words <= 0 {
		return 0
	}
	return min(100, max(0, p.Pos*100/p.Words))
}

// Finished says the reader stopped at the end.
func (p Progress) Finished() bool { return p.Words > 0 && p.Pos >= p.Words }

// Measure counts the words of the file at path, as the reader would parse it,
// and reads where store says the reader left off.
func Measure(store *state.Store, path string) (Progress, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Progress{}, fmt.Errorf("count words in %s: %w", path, err)
	}
	parse := doc.ParseText
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".md" || ext == ".markdown" {
		parse = doc.ParseMarkdown
	}
	d, err := parse(bytes.NewReader(raw))
	if err != nil {
		return Progress{}, fmt.Errorf("count words in %s: %w", path, err)
	}
	words := d.WordCount()
	return Progress{Pos: store.Load(path, words).Pos, Words: words}, nil
}
