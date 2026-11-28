package explorer

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Kind says what osmo can do with a file.
type Kind int

const (
	Supported Kind = iota // read as Markdown
	Text                  // read as plain text
	Empty                 // nothing in it, so nothing to read
	Other                 // binary or a type osmo does not read: left to the system viewer
	TooLarge              // text, but over MaxSize, which the reader refuses
)

// Readable says the reader can open the file.
func (k Kind) Readable() bool { return k == Supported || k == Text || k == Empty }

// Detect classifies a file from its name, its size and the first SniffBytes of
// it (or all of it when smaller). The same rules refuse a file in the reader.
func Detect(name string, size int64, head []byte) Kind {
	if size == 0 {
		return Empty
	}
	if size > MaxSize {
		return TooLarge
	}
	if _, refused := UnsupportedKind(name); refused {
		return Other
	}
	whole := int64(len(head)) >= size
	switch {
	case whole && (bytes.IndexByte(head, 0) >= 0 || !utf8.Valid(head)):
		return Other
	case !whole && !LooksLikeText(head):
		return Other
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return Supported
	}
	return Text
}

// Show is which files the tree lists. The zero value is the default.
type Show int

const (
	ShowText      Show = iota // Markdown and text
	ShowAll                   // every file
	ShowSupported             // Markdown only
)

func (s Show) String() string {
	return [...]string{"text", "all", "supported"}[s]
}

// Next is the state a key press cycles to.
func (s Show) Next() Show {
	return [...]Show{ShowAll, ShowSupported, ShowText}[s]
}

// Includes says whether files of kind k are listed.
func (s Show) Includes(k Kind) bool {
	switch s {
	case ShowSupported:
		return k == Supported
	case ShowText:
		return k.Readable()
	}
	return true
}
