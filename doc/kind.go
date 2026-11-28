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

// unsupportedExt lists file types that are refused by name, with what to call
// them in the message. It is the only such list: a later card that adds a
// reader for a type removes its line here.
var unsupportedExt = map[string]string{
	".pdf":  "PDF",
	".epub": "EPUB",
	".docx": "Word",
	".png":  "image",
	".jpg":  "image",
	".jpeg": "image",
	".gif":  "image",
	".zip":  "archive",
	".gz":   "archive",
}

// UnsupportedKind says what to call a file that is refused by its extension.
func UnsupportedKind(path string) (kind string, ok bool) {
	kind, ok = unsupportedExt[strings.ToLower(filepath.Ext(path))]
	return kind, ok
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
