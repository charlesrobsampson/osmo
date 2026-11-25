package main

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

	"github.com/charlesrobsampson/osmo/internal/doc"
)

// sourceKind says where the document comes from.
type sourceKind int

const (
	fromNone  sourceKind = iota // nothing to read: no path, nothing piped
	fromFile                    // a path on the command line
	fromStdin                   // piped or redirected standard input
	fromLast                    // -c: the last document read
)

// source is the chosen input.
type source struct {
	kind sourceKind
	path string // for fromFile
}

// selectInput decides where the document comes from. stdinData says standard
// input is a pipe or file rather than a terminal. A path wins over piped data;
// "-" names standard input explicitly.
func selectInput(opts options, stdinData bool) (source, error) {
	switch {
	case opts.resume && opts.path != "":
		return source{}, errors.New("-c resumes the last document and cannot be combined with a path")
	case opts.resume:
		return source{kind: fromLast}, nil
	case opts.path == "-":
		if !stdinData {
			return source{}, errors.New("- reads standard input, but nothing is piped in")
		}
		return source{kind: fromStdin}, nil
	case opts.path != "":
		return source{kind: fromFile, path: opts.path}, nil
	case stdinData:
		return source{kind: fromStdin}, nil
	}
	return source{}, nil
}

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

const (
	sniffBytes = 8 << 10  // how much of the start is checked for text
	maxInput   = 64 << 20 // a larger input is refused
)

// checkExt refuses a path whose extension is in unsupportedExt.
func checkExt(path string) error {
	if kind, ok := unsupportedExt[strings.ToLower(filepath.Ext(path))]; ok {
		return unsupported(path, kind)
	}
	return nil
}

func unsupported(name, kind string) error {
	if kind != "" {
		kind = " (" + kind + ")"
	}
	return fmt.Errorf("%s: unsupported file type%s: osmo reads text and Markdown", name, kind)
}

// looksLikeText reports whether b, the start of an input, can be text: no NUL
// byte and valid UTF-8, allowing a character cut off at the end of the sample.
func looksLikeText(b []byte) bool {
	if bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	for i := 0; i < 3 && i < len(b) && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return utf8.Valid(b)
}

// parseInput reads r, named name in messages, as Markdown or plain text. It
// refuses input that is not text and input over maxInput bytes.
func parseInput(r io.Reader, name string, markdown bool) (*doc.Document, error) {
	br := bufio.NewReaderSize(r, sniffBytes)
	head, err := br.Peek(sniffBytes)
	if err != nil && err != io.EOF && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, fmt.Errorf("cannot read %s: %w", name, err)
	}
	if len(head) == 0 && name == stdinName {
		return nil, errors.New("nothing to read on standard input")
	}
	if len(head) == sniffBytes {
		// A full sample may end inside a character; a short one is the whole input.
		if !looksLikeText(head) {
			return nil, unsupported(name, "")
		}
	} else if !utf8.Valid(head) || bytes.IndexByte(head, 0) >= 0 {
		return nil, unsupported(name, "")
	}
	lr := &io.LimitedReader{R: br, N: maxInput + 1}
	// Read it all first so the size check comes before parsing.
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", name, err)
	}
	if len(data) > maxInput {
		return nil, fmt.Errorf("%s is larger than %d MiB", name, maxInput>>20)
	}
	if markdown {
		return doc.ParseMarkdown(bytes.NewReader(data))
	}
	return doc.ParseText(bytes.NewReader(data))
}

const stdinName = "standard input"

// openError words a failure to open a path without Go's wrapping.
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

// loadDocument reads path: Markdown for .md and .markdown, plain text otherwise.
func loadDocument(path string) (*doc.Document, error) {
	if err := checkExt(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, openError(path, err)
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return parseInput(f, path, true)
	}
	return parseInput(f, path, false)
}
