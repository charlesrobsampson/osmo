package doc_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/doc/convo"
	"pgregory.net/rapid"
)

func codeWords(d *doc.Document) []string {
	var out []string
	for _, w := range d.Words() {
		if w.Code {
			out = append(out, w.Text)
		}
	}
	return out
}

func TestWordCodeFlag(t *testing.T) {
	tests := []struct {
		name, md string
		want     []string
	}{
		{"span of two words", "use `go test` now", []string{"go", "test"}},
		{"punctuation outside the span", "run `go`, then stop", []string{"go,"}},
		{"span inside a word", "pre`fix`post is odd", []string{"prefixpost"}},
		{"double backticks around one", "see ``a ` b`` here", []string{"a", "`", "b"}},
		{"emphasis and link around code", "**bold `x`** and [`y`](https://a.b)", []string{"x", "y"}},
		{"heading", "# Run `make`\n\nplain", []string{"make"}},
		{"list item and quote", "- call `f`\n\n> and `g`", []string{"f", "g"}},
		{"after an em dash", "wait—`y` ok", []string{"y"}},
		{"before an em dash", "x`y`—z ok", []string{"x" + "y—"}},
		{"fenced code is a block", "```\nfmt.Println()\n```\n\nplain", nil},
		{"table cells are a block", "| a |\n|---|\n| `b` |\n\nplain", nil},
		{"no code", "just words here", nil},
		{"unclosed backtick is text", "a ` b", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := doc.ParseMarkdown(strings.NewReader(tt.md))
			if err != nil {
				t.Fatal(err)
			}
			if got := codeWords(d); !slices.Equal(got, tt.want) {
				t.Errorf("code words = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWordCodeFlagOtherFormats(t *testing.T) {
	text, _ := doc.ParseText(strings.NewReader("use `go test` now"))
	if got := codeWords(text); got != nil {
		t.Errorf("plain text marks %q, want none", got)
	}
	js, err := doc.ParseJSON(strings.NewReader(`{"a": "` + "`x`" + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := codeWords(js); got != nil {
		t.Errorf("JSON marks %q, want none", got)
	}
}

func TestWordCodeFlagSurvivesJoining(t *testing.T) {
	body, _ := doc.ParseMarkdown(strings.NewReader("one\n\nrun `x` two"))
	var b doc.Builder
	b.Section("A", body)
	b.Section("B", body)
	joined := b.Build()
	if got, want := codeWords(joined), []string{"x", "x"}; !slices.Equal(got, want) {
		t.Errorf("builder: %q, want %q", got, want)
	}
	last, _ := joined.Word(joined.WordCount() - 1)
	if last.Text != "two" || last.Sentence != joined.SentenceCount()-1 || last.Paragraph != joined.ParagraphCount()-1 {
		t.Errorf("builder: last word %+v of %d sentences, %d paragraphs", last, joined.SentenceCount(), joined.ParagraphCount())
	}
	res, err := convo.Parse(strings.NewReader("user: run `ls` now\nassistant: ok\n"), convo.Text)
	if err != nil {
		t.Fatal(err)
	}
	if got := codeWords(res.Doc()); !slices.Equal(got, []string{"ls"}) {
		t.Errorf("conversation: %q, want [ls]", got)
	}
	for i := range res.Doc().WordCount() {
		w, _ := res.Doc().Word(i)
		if w.Text == "now" && (w.Sentence >= res.Doc().SentenceCount() || w.Paragraph >= res.Doc().ParagraphCount()) {
			t.Errorf("conversation: %+v outside %d sentences, %d paragraphs", w, res.Doc().SentenceCount(), res.Doc().ParagraphCount())
		}
	}
}

func TestWordCodeFlagProperties(t *testing.T) {
	type piece struct {
		text string
		code bool
	}
	texts := []string{"a", "b.", "Dr.", "x—y", "x—", "Hello", "end?", "c d", "e.g."}
	pieceGen := rapid.Custom(func(t *rapid.T) piece {
		return piece{rapid.SampledFrom(texts).Draw(t, "text"), rapid.Bool().Draw(t, "code")}
	})
	rapid.Check(t, func(t *rapid.T) {
		var coded, plain strings.Builder
		for i, para := range rapid.SliceOfN(rapid.SliceOfN(pieceGen, 1, 8), 1, 4).Draw(t, "paragraphs") {
			if i > 0 {
				coded.WriteString("\n\n")
				plain.WriteString("\n\n")
			}
			for j, p := range para {
				if j > 0 {
					coded.WriteByte(' ')
					plain.WriteByte(' ')
				}
				plain.WriteString(p.text)
				if p.code {
					coded.WriteString("`" + p.text + "`")
				} else {
					coded.WriteString(p.text)
				}
			}
		}
		with, err := doc.ParseMarkdown(strings.NewReader(coded.String()))
		if err != nil {
			t.Fatal(err)
		}
		without, _ := doc.ParseMarkdown(strings.NewReader(plain.String()))
		if with.WordCount() != without.WordCount() {
			t.Fatalf("%q: %d words, %d without code", coded.String(), with.WordCount(), without.WordCount())
		}
		for i := range with.WordCount() {
			a, _ := with.Word(i)
			b, _ := without.Word(i)
			a.Code = false
			if a != b {
				t.Fatalf("%q: word %d is %+v, without code %+v", coded.String(), i, a, b)
			}
		}
	})
}
