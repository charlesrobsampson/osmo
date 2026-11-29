package doc

import (
	"reflect"
	"strings"
	"testing"
	"unicode"

	"pgregory.net/rapid"
)

// mdText draws strings that mix random runes with Markdown syntax and the pieces
// the sentence splitter cares about.
func mdText() *rapid.Generator[string] {
	pieces := []string{
		" ", "  ", "\n", "\n\n", "\r\n", "\t", " ", " ", "word", "Word.", "e.g.", "U.S.", "—",
		"#", "## ", "### ", "# ", "\n# ", "\n## ", "\n###### ", "\n=====\n", "\n-----\n", "---\n", "\n---\n", "...\n",
		"*", "**", "_", "`", "``", "\n```\n", "\n```mermaid\n", "\n```dot\n", "\n~~~plantuml\n", "\n    ",
		"[", "]", "(", ")", "![", "](x.png)", "![a](b.png \"t\")", "[l](u)", "<https://a.b>", "<b>", "<br>", "<request>", "</id>", "<!-- c -->", "&amp;", "\\",
		"| a | b |\n|---|---|\n| 1 | 2 |\n", "\n| a |\n|:-:|\n", "|", "\n- ", "\n1. ", "\n> ", "\n  - ", "\xff",
	}
	piece := rapid.OneOf(rapid.SampledFrom(pieces), rapid.String())
	return rapid.Custom(func(t *rapid.T) string {
		return strings.Join(rapid.SliceOf(piece).Draw(t, "pieces"), "")
	})
}

func parseMDProp(t *rapid.T, in string) *Document {
	d, err := ParseMarkdown(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func paragraphStarts(d *Document) map[int]bool {
	m := map[int]bool{d.WordCount(): true}
	for _, p := range d.paragraphs {
		m[p.Start] = true
	}
	return m
}

func TestPropMarkdownWordsAndSpans(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := parseMDProp(t, mdText().Draw(t, "in"))
		n := d.WordCount()
		for i, w := range d.words {
			if w.Text == "" || strings.IndexFunc(w.Text, unicode.IsSpace) >= 0 {
				t.Fatalf("bad word %q at %d", w.Text, i)
			}
		}
		if (n == 0) != (d.SentenceCount() == 0) || (n == 0) != (d.ParagraphCount() == 0) {
			t.Fatalf("counts disagree: %d words, %d sentences, %d paragraphs", n, d.SentenceCount(), d.ParagraphCount())
		}
		for kind, spans := range map[string][]Span{"sentence": d.sentences, "paragraph": d.paragraphs} {
			next := 0
			for i, sp := range spans {
				if sp.Start != next || sp.End <= sp.Start {
					t.Fatalf("%s %d = %v, want to start at %d and be non-empty", kind, i, sp, next)
				}
				next = sp.End
			}
			if next != n {
				t.Fatalf("%s spans end at %d, want %d", kind, next, n)
			}
		}
		for pos, w := range d.words {
			s, _ := d.Sentence(w.Sentence)
			p, _ := d.Paragraph(w.Paragraph)
			if pos < s.Start || pos >= s.End || pos < p.Start || pos >= p.End || s.Start < p.Start || s.End > p.End {
				t.Fatalf("word %d outside its sentence %v or paragraph %v", pos, s, p)
			}
		}
	})
}

// A block sits between two paragraphs (or at an end), never inside a run of words.
func TestPropBlockPositions(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := parseMDProp(t, mdText().Draw(t, "in"))
		starts := paragraphStarts(d)
		prev := 0
		for i, b := range d.blocks {
			if b.Pos < prev || b.Pos > d.WordCount() {
				t.Fatalf("block %d at %d: out of order or range (previous %d, %d words)", i, b.Pos, prev, d.WordCount())
			}
			if !starts[b.Pos] {
				t.Fatalf("block %d at %d falls inside a word run", i, b.Pos)
			}
			switch b.Kind {
			case BlockTable, BlockCode, BlockImage, BlockDiagram:
			default:
				t.Fatalf("block %d has kind %q", i, b.Kind)
			}
			if b.Kind == BlockDiagram && !diagramLangs[b.Lang] {
				t.Fatalf("diagram block %d has lang %q", i, b.Lang)
			}
			if b.Kind == BlockImage && !strings.HasPrefix(b.Raw, "![") {
				t.Fatalf("image block %d raw %q", i, b.Raw)
			}
			prev = b.Pos
		}
	})
}

func TestPropHeadings(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := parseMDProp(t, mdText().Draw(t, "in"))
		starts := paragraphStarts(d)
		prev := 0
		for i, h := range d.headings {
			if h.Pos < prev || h.Pos > d.WordCount() || !starts[h.Pos] {
				t.Fatalf("heading %d at %d: out of order, range or paragraph start (previous %d)", i, h.Pos, prev)
			}
			if h.Level < 1 || h.Level > 6 {
				t.Fatalf("heading %d level %d", i, h.Level)
			}
			// the parent is the nearest earlier heading with a lower level
			want := -1
			for j := i - 1; j >= 0; j-- {
				if d.headings[j].Level < h.Level {
					want = j
					break
				}
			}
			if h.Parent != want {
				t.Fatalf("heading %d (level %d) parent %d, want %d", i, h.Level, h.Parent, want)
			}
			if strings.Join(strings.Fields(h.Title), " ") != h.Title {
				t.Fatalf("heading %d title %q not normalised", i, h.Title)
			}
			prev = h.Pos
		}
	})
}

func TestPropMarkdownDeterministic(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := mdText().Draw(t, "in")
		a, b := parseMDProp(t, in), parseMDProp(t, in)
		if !reflect.DeepEqual(a, b) {
			t.Fatal("two parses differ")
		}
	})
}

// Text with no Markdown syntax parses the same as plain text.
func TestPropPlainWordsMatchText(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rapid.StringMatching(`([A-Za-z]+[.,!?]? ?\n?){0,20}`).Draw(t, "in")
		md := parseMDProp(t, in)
		txt, err := ParseText(strings.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		if len(md.words) != len(txt.words) {
			t.Fatalf("md %d words, text %d", len(md.words), len(txt.words))
		}
		for i := range md.words {
			if md.words[i].Text != txt.words[i].Text {
				t.Fatalf("word %d: %q vs %q", i, md.words[i].Text, txt.words[i].Text)
			}
		}
	})
}

func TestMarkdownUnknownTagsKeepTheirText(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		name := rapid.StringMatching(`x[a-z]{2,8}`).Draw(t, "name")
		d := parseMDProp(t, "before <"+name+"> after")
		if got := paragraphsText(d); got != "before <"+name+"> after" {
			t.Fatalf("got %q", got)
		}
	})
}

func paragraphsText(d *Document) string { return strings.Join(paragraphs(d), "\n") }
