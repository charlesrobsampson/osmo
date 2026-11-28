package doc

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Format says how Read parses text.
type Format int

const (
	FormatText Format = iota
	FormatMarkdown
	FormatJSON // JSON and JSONC; input that is not JSON reads as text, with a Note
	FormatAuto // text, JSON when the input starts with { or [ and is JSON, or an EPUB book when it is one
	FormatEPUB // an EPUB book, read as a section tree
)

// FormatOf is FormatMarkdown for a name ending in .md or .markdown, FormatJSON for
// .json or .jsonc, FormatEPUB for .epub, and FormatText for any other.
func FormatOf(name string) Format {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return FormatMarkdown
	case ".json", ".jsonc":
		return FormatJSON
	case ".epub":
		return FormatEPUB
	}
	return FormatText
}

// ErrUnsupported is matched by the error for input that is not text, or whose name
// says it is a type osmo does not read.
var ErrUnsupported = errors.New("unsupported file type")

// ErrTooLarge is matched by the error for input over MaxSize bytes.
var ErrTooLarge = errors.New("input is too large")

// ErrNoInput is matched by the error for a reader that gave no bytes at all.
var ErrNoInput = errors.New("nothing to read")

// refusal is an error with its own wording that still matches a sentinel.
type refusal struct {
	msg      string
	sentinel error
}

func (e *refusal) Error() string        { return e.msg }
func (e *refusal) Is(target error) bool { return target == e.sentinel }

func unsupported(name, kind string) error {
	if kind != "" {
		kind = " (" + kind + ")"
	}
	return &refusal{fmt.Sprintf("%s: unsupported file type%s: osmo reads text and Markdown", name, kind), ErrUnsupported}
}

// Read parses r, called name in error messages, as f. It refuses input that is not
// text or an EPUB book (ErrUnsupported), input over MaxSize bytes (ErrTooLarge) and input with no
// bytes (ErrNoInput), and reads nothing beyond MaxSize+1 bytes.
func Read(r io.Reader, name string, f Format) (*Document, error) {
	br := bufio.NewReaderSize(r, SniffBytes)
	head, err := br.Peek(SniffBytes)
	if err != nil && err != io.EOF && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, fmt.Errorf("cannot read %s: %w", name, err)
	}
	if len(head) == 0 {
		return nil, &refusal{"nothing to read on " + name, ErrNoInput}
	}
	if f == FormatEPUB || (f == FormatAuto && isEPUBHead(head)) {
		data, err := io.ReadAll(&io.LimitedReader{R: br, N: MaxSize + 1})
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %w", name, err)
		}
		if len(data) > MaxSize {
			return nil, &refusal{fmt.Sprintf("%s is larger than %d MiB", name, MaxSize>>20), ErrTooLarge}
		}
		d, err := ParseEPUB(bytes.NewReader(data), int64(len(data)), EPUBLimits{})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		return d, nil
	}
	if len(head) == SniffBytes {
		// A full sample may end inside a character; a short one is the whole input.
		if !LooksLikeText(head) {
			return nil, unsupported(name, "")
		}
	} else if !utf8.Valid(head) || bytes.IndexByte(head, 0) >= 0 {
		return nil, unsupported(name, "")
	}
	// Read it all first so the size check comes before parsing.
	data, err := io.ReadAll(&io.LimitedReader{R: br, N: MaxSize + 1})
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", name, err)
	}
	if len(data) > MaxSize {
		return nil, &refusal{fmt.Sprintf("%s is larger than %d MiB", name, MaxSize>>20), ErrTooLarge}
	}
	switch f {
	case FormatMarkdown:
		return ParseMarkdown(bytes.NewReader(data))
	case FormatJSON, FormatAuto:
		if f == FormatAuto && !startsLikeJSON(data) {
			break
		}
		d, err := ParseJSON(bytes.NewReader(data))
		var invalid *JSONError
		if !errors.As(err, &invalid) {
			return d, err
		}
		d, err = ParseText(bytes.NewReader(data))
		if f == FormatJSON && d != nil {
			d.note = fmt.Sprintf("not valid JSON, reading as text (line %d)", invalid.Line)
		}
		return d, err
	}
	return ParseText(bytes.NewReader(data))
}

// Open opens path for reading. It refuses a name that UnsupportedKind lists and a
// folder, and words a failure to open without Go's wrapping.
func Open(path string) (*os.File, error) {
	if kind, ok := UnsupportedKind(path); ok {
		return nil, unsupported(path, kind)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, openError(path, err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, openError(path, err)
	}
	if info.IsDir() {
		f.Close()
		return nil, fmt.Errorf("%s is a directory", path)
	}
	return f, nil
}

func openError(path string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		reason := pe.Err.Error()
		switch {
		case errors.Is(err, fs.ErrNotExist):
			reason = "no such file"
		case errors.Is(err, fs.ErrPermission):
			reason = "permission denied"
		}
		return fmt.Errorf("cannot read %s: %s", path, reason)
	}
	return fmt.Errorf("cannot read %s: %w", path, err)
}

// Load reads the file at path, as Markdown for .md and .markdown, as JSON for .json
// and .jsonc, as an EPUB book for .epub or any file that starts like one, and as
// plain text otherwise; a name with no extension is JSON when
// the file is at most SniffBytes, starts with { or [ and is JSON, as Detect says. An empty file is an empty document.
func Load(path string) (*Document, error) {
	f, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	format := FormatOf(path)
	if format != FormatEPUB {
		head := make([]byte, epubSniffBytes)
		n, _ := f.ReadAt(head, 0)
		if isEPUBHead(head[:n]) {
			format = FormatEPUB
		}
	}
	if format == FormatEPUB {
		info, err := f.Stat()
		if err != nil {
			return nil, openError(path, err)
		}
		switch {
		case info.Size() == 0:
			return &Document{}, nil
		case info.Size() > MaxSize:
			return nil, &refusal{fmt.Sprintf("%s is larger than %d MiB", path, MaxSize>>20), ErrTooLarge}
		}
		d, err := ParseEPUB(f, info.Size(), EPUBLimits{})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return d, nil
	}
	// Detect only checks a sample, so a larger file with no extension stays text
	// here too, and the explorer and the reader agree.
	if info, err := f.Stat(); err == nil && format == FormatText && filepath.Ext(path) == "" && info.Size() <= SniffBytes {
		format = FormatAuto
	}
	d, err := Read(f, path, format)
	if errors.Is(err, ErrNoInput) {
		return &Document{}, nil
	}
	return d, err
}

// epubSniffBytes is enough to see a zip's first entry: the mimetype file an EPUB
// must start with.
const epubSniffBytes = 256

// isEPUBHead says head, the start of a file, is a zip whose first entry is the
// mimetype of an EPUB book.
func isEPUBHead(head []byte) bool {
	return bytes.HasPrefix(head, []byte("PK\x03\x04")) &&
		bytes.Contains(head[:min(len(head), epubSniffBytes)], []byte("mimetypeapplication/epub+zip"))
}

// startsLikeJSON says the first byte of data after a byte order mark and blanks is
// { or [.
func startsLikeJSON(data []byte) bool {
	data = bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), " \t\r\n")
	return len(data) > 0 && (data[0] == '{' || data[0] == '[')
}
