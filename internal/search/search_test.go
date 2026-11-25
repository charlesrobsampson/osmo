package search

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/internal/doc"
)

// fataler is what testing.TB and *rapid.T share.
type fataler interface {
	Helper()
	Fatal(args ...any)
}

func parse(t fataler, text string) *doc.Document {
	t.Helper()
	d, err := doc.ParseText(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestFind(t *testing.T) {
	const text = "The cat sat. The Cat ran.\n\nA dog barked at the CAT today."
	tests := []struct {
		name, text, query string
		want              []Match
	}{
		{"lowercase ignores case", text, "cat", []Match{{1, 1}, {4, 1}, {11, 1}}},
		{"uppercase is exact", text, "Cat", []Match{{4, 1}}},
		{"all caps is exact", text, "CAT", []Match{{11, 1}}},
		{"mixed case is exact", text, "cAt", nil},
		{"non-ASCII lowercase ignores case", "Élan vital élan", "élan", []Match{{0, 1}, {2, 1}}},
		{"non-ASCII uppercase is exact", "Élan vital élan", "Élan", []Match{{0, 1}}},
		{"across a sentence boundary", text, "sat. the", []Match{{2, 2}}},
		{"across a paragraph boundary", text, "ran. a dog", []Match{{5, 3}}},
		{"extra spaces in the query", text, "  sat.   the ", []Match{{2, 2}}},
		{"inside a word", text, "ark", []Match{{8, 1}}},
		{"punctuation stays attached", text, "ran.", []Match{{5, 1}}},
		{"two hits in one word make one match", "aaa", "aa", []Match{{0, 1}}},
		{"empty query", text, "", nil},
		{"blank query", text, "   ", nil},
		{"no match", text, "zebra", nil},
		{"empty document", "", "a", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := New(parse(t, tt.text)).Find(tt.query)
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("Find(%q) = %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestFindProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		words := rapid.SliceOf(rapid.StringMatching(`[a-cA-C.]{1,4}`)).Draw(t, "words")
		query := rapid.StringMatching(`[a-cA-C. ]{0,5}`).Draw(t, "query")
		d := parse(t, strings.Join(words, " "))
		prevEnd := 0
		for _, m := range New(d).Find(query) {
			if m.Pos < prevEnd || m.Words < 1 || m.Pos+m.Words > d.WordCount() {
				t.Fatalf("bad match %v after word %d", m, prevEnd)
			}
			prevEnd = m.Pos + m.Words
			var got []string
			for _, w := range d.Words[m.Pos:prevEnd] {
				got = append(got, w.Text)
			}
			haystack, needle := strings.Join(got, " "), strings.Join(strings.Fields(query), " ")
			if needle == strings.ToLower(needle) {
				haystack = strings.ToLower(haystack)
			}
			if !strings.Contains(haystack, needle) {
				t.Fatalf("%q does not contain %q", haystack, needle)
			}
		}
	})
}

func synthetic(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "word%d", i%97)
		if i%12 == 11 {
			b.WriteString(". ")
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// The check is about real elapsed time, so it reads the real clock.
func TestTenThousandWordsUnderBudget(t *testing.T) {
	d := parse(t, synthetic(10_000))
	for _, query := range []string{"word5", "d1", "Word9. word", "nothing like it"} {
		best := time.Hour
		for range 5 {
			start := time.Now()
			idx := New(d)
			idx.Find(query)
			best = min(best, time.Since(start))
		}
		if best > 100*time.Millisecond {
			t.Errorf("%q: index and search took %v, want under 100ms", query, best)
		}
	}
}

func BenchmarkFind10k(b *testing.B) {
	idx := New(parse(b, synthetic(10_000)))
	for b.Loop() {
		idx.Find("word5")
	}
}
