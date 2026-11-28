package doc_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/doc/convo"
	"pgregory.net/rapid"
)

const sampleMarkdown = `---
title: front matter is dropped
---
# Plan

First step. Then **the second** step.

## Details

- one item
- another item

| a | b |
|---|---|
| 1 | 2 |

` + "```go\nx := 1\n```" + `

` + "```mermaid\ngraph TD\n```" + `

![chart](chart.png)

# Review

Closing words.
`

func TestReadEveryFormat(t *testing.T) {
	tests := []struct {
		name       string
		file       string
		text       string
		words      int
		sentences  int
		paragraphs int
		headings   []string
		blocks     []doc.BlockKind
	}{
		{"plain text", "notes.txt", "One two. Three four.\n\nFive.\n", 5, 3, 2, nil, nil},
		{"unknown extension is text", "notes", "# not a heading\n", 4, 1, 1, nil, nil},
		{"markdown", "plan.md", sampleMarkdown, 0, 0, 0, []string{"Plan", "Details", "Review"},
			[]doc.BlockKind{doc.BlockTable, doc.BlockCode, doc.BlockDiagram, doc.BlockImage}},
		{"markdown long extension", "plan.markdown", "# Only\n", 1, 1, 1, []string{"Only"}, nil},
		{"upper case extension", "PLAN.MD", "# Only\n", 1, 1, 1, []string{"Only"}, nil},
		{"crlf", "a.txt", "one\r\ntwo\r\n", 2, 1, 1, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := doc.Read(strings.NewReader(tt.text), tt.file, doc.FormatOf(tt.file))
			if err != nil {
				t.Fatal(err)
			}
			if tt.words > 0 && (d.WordCount() != tt.words || d.SentenceCount() != tt.sentences || d.ParagraphCount() != tt.paragraphs) {
				t.Errorf("%d words, %d sentences, %d paragraphs; want %d, %d, %d",
					d.WordCount(), d.SentenceCount(), d.ParagraphCount(), tt.words, tt.sentences, tt.paragraphs)
			}
			var titles []string
			for _, h := range d.Headings() {
				titles = append(titles, h.Title)
			}
			if strings.Join(titles, "|") != strings.Join(tt.headings, "|") {
				t.Errorf("headings %q, want %q", titles, tt.headings)
			}
			var kinds []doc.BlockKind
			for _, b := range d.Blocks() {
				kinds = append(kinds, b.Kind)
			}
			if len(kinds) != len(tt.blocks) {
				t.Fatalf("blocks %v, want %v", kinds, tt.blocks)
			}
			for i := range kinds {
				if kinds[i] != tt.blocks[i] {
					t.Errorf("blocks %v, want %v", kinds, tt.blocks)
				}
			}
		})
	}
}

func TestMarkdownHeadingsHaveLevelsAndParents(t *testing.T) {
	d, err := doc.ParseMarkdown(strings.NewReader(sampleMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		title         string
		level, parent int
	}{{"Plan", 1, -1}, {"Details", 2, 0}, {"Review", 1, -1}}
	for i, w := range want {
		h, ok := d.Heading(i)
		if !ok || h.Title != w.title || h.Level != w.level || h.Parent != w.parent {
			t.Errorf("heading %d = %+v, want %+v", i, h, w)
		}
	}
	if _, ok := d.Heading(len(want)); ok {
		t.Error("a heading past the end exists")
	}
	if first, _ := d.Word(0); first.Text != "Plan" {
		t.Errorf("first word %q: a heading title is part of the word stream", first.Text)
	}
}

func TestReadRefusals(t *testing.T) {
	tests := []struct {
		name string
		text string
		want error
	}{
		{"nothing", "", doc.ErrNoInput},
		{"nul byte", "abc\x00def", doc.ErrUnsupported},
		{"too large", strings.Repeat("a ", doc.MaxSize/2+1), doc.ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := doc.Read(strings.NewReader(tt.text), "input", doc.FormatText)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	tests := []struct {
		name    string
		path    string
		words   int
		wantErr string
	}{
		{"markdown", write("a.md", "# Title\n\nbody words here\n"), 4, ""},
		{"empty file", write("empty.txt", ""), 0, ""},
		{"refused by name", write("pic.png", "not really a png"), 0, "unsupported file type (image)"},
		{"binary", write("blob.dat", "a\x00b"), 0, "unsupported file type"},
		{"missing", filepath.Join(dir, "gone.txt"), 0, "no such file"},
		{"folder", dir, 0, "is a directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := doc.Load(tt.path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || d.WordCount() != tt.words {
				t.Fatalf("%d words, error %v; want %d", d.WordCount(), err, tt.words)
			}
		})
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		size int64
		head string
		want doc.Kind
	}{
		{"a.md", 5, "hello", doc.Supported},
		{"a.txt", 5, "hello", doc.Text},
		{"a.txt", 0, "", doc.Empty},
		{"a.pdf", 5, "hello", doc.Other},
		{"a.txt", 3, "a\x00b", doc.Other},
		{"a.txt", doc.MaxSize + 1, "hello", doc.TooLarge},
	}
	for _, tt := range tests {
		if got := doc.Detect(tt.name, tt.size, []byte(tt.head)); got != tt.want {
			t.Errorf("Detect(%q, %d) = %v, want %v", tt.name, tt.size, got, tt.want)
		}
	}
}

func TestConversationThroughThePublicPackages(t *testing.T) {
	text := "=== user ===\nPlease review.\n=== agent ===\nDone.\n\n## Findings\n\nOne finding.\n"
	jsonl := `{"role":"user","text":"Please review."}` + "\n" +
		`{"role":"agent","text":"Done.\n\n## Findings\n\nOne finding."}` + "\n"
	for name, in := range map[string]string{"text": text, "json lines": jsonl} {
		t.Run(name, func(t *testing.T) {
			res, err := convo.Parse(strings.NewReader(in), convo.Auto)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Turns()) != 2 || res.Turns()[0].Role != "user" || res.Turns()[1].Role != "agent" {
				t.Fatalf("turns %+v", res.Turns())
			}
			finding, ok := res.Doc().Heading(2)
			if !ok || finding.Title != "Findings" || finding.Level != 3 || finding.Parent != res.Turns()[1].Heading {
				t.Errorf("heading 2 = %+v, want a level 3 heading under the agent turn", finding)
			}
			if got := res.Doc().WordText(res.Turns()[0].Words.Start); got != "Please" {
				t.Errorf("first word of turn 0 is %q", got)
			}
		})
	}
}

func TestPropParsingNeverPanicsAndHeadingsNest(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rapid.StringMatching(`[#a-z .\n|`+"`"+`!>*_-]{0,200}`).Draw(t, "input")
		raw := rapid.OneOf(rapid.Just(in), rapid.StringOf(rapid.Rune())).Draw(t, "bytes")
		docs := map[string]*doc.Document{}
		for name, f := range map[string]doc.Format{"text": doc.FormatText, "markdown": doc.FormatMarkdown} {
			parse := doc.ParseText
			if f == doc.FormatMarkdown {
				parse = doc.ParseMarkdown
			}
			d, err := parse(strings.NewReader(raw))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			docs[name] = d
		}
		for _, f := range []convo.Format{convo.Auto, convo.Text, convo.JSONL} {
			res, err := convo.Parse(strings.NewReader(raw), f)
			if err != nil {
				t.Fatal(err)
			}
			docs[fmt.Sprint("convo", f)] = res.Doc()
		}
		for name, d := range docs {
			for i, h := range d.Headings() {
				if h.Parent >= i {
					t.Fatalf("%s: heading %d has parent %d, not earlier", name, i, h.Parent)
				}
				if h.Parent >= 0 {
					if p, _ := d.Heading(h.Parent); p.Level >= h.Level {
						t.Fatalf("%s: heading %d (level %d) under level %d", name, i, h.Level, p.Level)
					}
				}
				if h.Pos < 0 || h.Pos > d.WordCount() {
					t.Fatalf("%s: heading %d at %d outside %d words", name, i, h.Pos, d.WordCount())
				}
			}
		}
	})
}

func TestBuilderTakesANilBody(t *testing.T) {
	body, _ := doc.ParseText(strings.NewReader("two words"))
	tests := []struct {
		name  string
		body  *doc.Document
		words int
	}{
		{"nil body", nil, 0},
		{"empty body", &doc.Document{}, 0},
		{"body with words", body, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b doc.Builder
			heading, span := b.Section("x", tt.body)
			d := b.Build()
			if h, ok := d.Heading(heading); !ok || h.Title != "x" || h.Level != 1 {
				t.Errorf("heading %d = %+v", heading, h)
			}
			if span.End-span.Start != tt.words || d.WordCount() != tt.words {
				t.Errorf("span %+v, %d words, want %d", span, d.WordCount(), tt.words)
			}
		})
	}
}

func TestBuilderNestsASubsectionUnderTheLatestSection(t *testing.T) {
	read := func(s string) *doc.Document {
		d, err := doc.ParseMarkdown(strings.NewReader(s))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	var b doc.Builder
	b.Section("agent", read("said this"))
	b.Subsection("tool: Bash", read("# inner\n\nran"))
	b.Subsection("result", read("ok"))
	b.Section("user", read("next"))
	b.Subsection("orphan child", read("x"))
	d := b.Build()

	type h struct {
		title         string
		level, parent int
	}
	var got []h
	for _, x := range d.Headings() {
		got = append(got, h{x.Title, x.Level, x.Parent})
	}
	want := []h{{"agent", 1, -1}, {"tool: Bash", 2, 0}, {"inner", 3, 1}, {"result", 2, 0}, {"user", 1, -1}, {"orphan child", 2, 4}}
	if !slices.Equal(got, want) {
		t.Errorf("headings = %v, want %v", got, want)
	}
}

func TestBuilderSubsectionWithoutASectionIsASection(t *testing.T) {
	var b doc.Builder
	i, _ := b.Subsection("alone", nil)
	if h, _ := b.Build().Heading(i); h.Level != 1 || h.Parent != -1 {
		t.Errorf("heading = %+v, want level 1 and no parent", h)
	}
}
