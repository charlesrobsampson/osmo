package explorer

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/charlesrobsampson/osmo/doc"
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

// Measure counts the words of the file called name in fsys, as the reader
// would parse it, and reads where store says the reader left off in the
// document at key, the file's path on disk.
func Measure(store *state.Store, fsys fs.FS, name, key string) (Progress, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Progress{}, fmt.Errorf("count words in %s: %w", name, err)
	}
	parse := doc.ParseText
	ext := strings.ToLower(path.Ext(name))
	switch {
	case doc.Detect(name, int64(len(raw)), raw[:min(len(raw), doc.SniffBytes)]) == doc.Book:
		parse = func(r io.Reader) (*doc.Document, error) { return doc.Read(r, name, doc.FormatEPUB) }
	case ext == ".md" || ext == ".markdown":
		parse = doc.ParseMarkdown
	}
	d, err := parse(bytes.NewReader(raw))
	if err != nil {
		return Progress{}, fmt.Errorf("count words in %s: %w", name, err)
	}
	words := d.WordCount()
	return Progress{Pos: store.Load(key, words).Pos, Words: words}, nil
}
