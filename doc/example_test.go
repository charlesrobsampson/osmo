package doc_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charlesrobsampson/osmo/doc"
)

func ExampleParseText() {
	d, _ := doc.ParseText(strings.NewReader("One two. Three four.\n\nFive."))
	fmt.Println(d.WordCount(), d.SentenceCount(), d.ParagraphCount())
	// Output: 5 3 2
}

func ExampleParseMarkdown() {
	d, _ := doc.ParseMarkdown(strings.NewReader("# Plan\n\nDo it.\n\n## Steps\n\nFirst.\n"))
	for i, h := range d.Headings() {
		fmt.Println(i, h.Level, h.Title, "parent", h.Parent)
	}
	// Output:
	// 0 1 Plan parent -1
	// 1 2 Steps parent 0
}

func ExampleParseJSON() {
	d, _ := doc.ParseJSON(strings.NewReader(`{
  // who owns it
  "name": "osmo",
  "authors": [{"name": "ann"}, {"name": "bob"}]
}`))
	for i, h := range d.Headings() {
		fmt.Println(i, h.Level, h.Title, "parent", h.Parent)
	}

	_, err := doc.ParseJSON(strings.NewReader("{\n\"a\" 1}"))
	var invalid *doc.JSONError
	fmt.Println(errors.As(err, &invalid), invalid.Line)
	// Output:
	// 0 1 name parent -1
	// 1 1 authors parent -1
	// 2 2 [0] ann parent 1
	// 3 3 name parent 2
	// 4 2 [1] bob parent 1
	// 5 3 name parent 4
	// true 2
}

func ExampleRead() {
	d, err := doc.Read(strings.NewReader("Some words to read."), "notes.txt", doc.FormatOf("notes.txt"))
	fmt.Println(d.WordCount(), err)

	_, err = doc.Read(strings.NewReader("a\x00b"), "blob", doc.FormatText)
	fmt.Println(err)
	// Output:
	// 4 <nil>
	// blob: unsupported file type: osmo reads text and Markdown
}

func ExampleLoad() {
	dir, _ := os.MkdirTemp("", "osmo-example")
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "plan.md")
	_ = os.WriteFile(path, []byte("# Plan\n\nShip it.\n"), 0o644)

	d, err := doc.Load(path)
	fmt.Println(d.WordCount(), d.HeadingCount(), err)
	// Output: 3 1 <nil>
}

func ExampleDetect() {
	head := []byte("# Notes\n")
	fmt.Println(doc.Detect("notes.md", int64(len(head)), head) == doc.Supported)
	fmt.Println(doc.Detect("photo.png", 1000, []byte("\x89PNG")) == doc.Other)
	// Output:
	// true
	// true
}

func ExampleBuilder() {
	body, _ := doc.ParseMarkdown(strings.NewReader("Hello there."))
	var b doc.Builder
	b.Section("first", body)
	heading, words := b.Section("second", body)
	d := b.Build()
	fmt.Println(d.WordCount(), heading, words.Start, words.End)
	// Output: 4 1 2 4
}
