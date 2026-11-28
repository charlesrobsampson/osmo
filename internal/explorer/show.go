package explorer

import "github.com/charlesrobsampson/osmo/doc"

// Show is which files the tree lists. The zero value is the default.
type Show int

const (
	ShowText      Show = iota // Markdown and text
	ShowAll                   // every file
	ShowSupported             // Markdown and EPUB books
)

func (s Show) String() string {
	return [...]string{"text", "all", "supported"}[s]
}

// Next is the state a key press cycles to.
func (s Show) Next() Show {
	return [...]Show{ShowAll, ShowSupported, ShowText}[s]
}

// Includes says whether files of kind k are listed.
func (s Show) Includes(k doc.Kind) bool {
	switch s {
	case ShowSupported:
		return k == doc.Supported || k == doc.Book
	case ShowText:
		return k.Readable()
	}
	return true
}
