package doc

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	SniffBytes = 8 << 10  // how much of the start is checked for text
	MaxSize    = 64 << 20 // a larger input is refused
)

// UnsupportedKind says what to call a file that is refused by its extension, with
// the name to use in a message. It is the only such list: a later card that adds a
// reader for a type removes its line here.
func UnsupportedKind(path string) (kind string, ok bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		return "PDF", true
	case ".docx":
		return "Word", true
	case ".png", ".jpg", ".jpeg", ".gif":
		return "image", true
	case ".zip", ".gz":
		return "archive", true
	}
	return "", false
}

// LooksLikeText reports whether b, the start of an input, can be text: no NUL
// byte and valid UTF-8, allowing a character cut off at the end of the sample.
func LooksLikeText(b []byte) bool {
	if bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	for i := 0; i < 3 && i < len(b) && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return utf8.Valid(b)
}

// Kind says what osmo can do with a file.
type Kind int

const (
	Supported Kind = iota // read as Markdown
	Text                  // read as plain text
	Empty                 // nothing in it, so nothing to read
	Other                 // binary or a type osmo does not read: left to the system viewer
	TooLarge              // text, but over MaxSize, which the reader refuses
	JSON                  // read as JSON: a .json or .jsonc name, or a short extension-less file that parses
	Book                  // an EPUB book: a zip with an .epub name, or one that starts with the EPUB mimetype
)

// Readable says the reader can open the file.
func (k Kind) Readable() bool {
	return k == Supported || k == Text || k == Empty || k == JSON || k == Book
}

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
	if strings.EqualFold(filepath.Ext(name), ".epub") {
		if bytes.HasPrefix(head, []byte("PK\x03\x04")) {
			return Book
		}
		return Other
	}
	if isEPUBHead(head) {
		return Book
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
	case ".json", ".jsonc":
		return JSON
	case "":
		// A sample that is not the whole file cannot be checked, so it stays text.
		if whole && startsLikeJSON(head) {
			if _, err := ParseJSON(bytes.NewReader(head)); err == nil {
				return JSON
			}
		}
	}
	return Text
}
