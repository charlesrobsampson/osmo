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
	if got, want := codeWords(b.Build()), []string{"x", "x"}; !slices.Equal(got, want) {
		t.Errorf("builder: %q, want %q", got, want)
	}
	res, err := convo.Parse(strings.NewReader("user: run `ls` now\nassistant: ok\n"), convo.Text)
	if err != nil {
		t.Fatal(err)
	}
	if got := codeWords(res.Doc()); !slices.Equal(got, []string{"ls"}) {
		t.Errorf("conversation: %q, want [ls]", got)
	}
}

func TestWordCodeFlagProperties(t *testing.T) {
	parts := rapid.SampledFrom([]string{"a", "b.", "Dr.", "x—y", " ", "\n\n", "`", "``", "`c d`", "*", "[", "](u)"})
	rapid.Check(t, func(t *rapid.T) {
		src := strings.Join(rapid.SliceOf(parts).Draw(t, "parts"), "")
		d, err := doc.ParseMarkdown(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(src, "`") && codeWords(d) != nil {
			t.Fatalf("no backtick in %q but code words %q", src, codeWords(d))
		}
		var all []string
		for _, w := range d.Words() {
			all = append(all, w.Text)
		}
		if got := d.WordCount(); got != len(all) {
			t.Fatalf("WordCount %d, Words %d", got, len(all))
		}
	})
}
