package doc

import (
	"strings"
	"testing"
	"unicode"

	"pgregory.net/rapid"
)

// text draws strings that mix random runes with the pieces the parser cares about.
func text() *rapid.Generator[string] {
	pieces := []string{
		" ", "  ", "\n", "\n\n", "\r\n", "\t", " ", " ",
		".", "...", "…", "!", "?", "—", "\"", "“", "”", "(", ")",
		"e.g.", "Dr.", "J.", "U.S.", "https://a.b/c.d", "3.14", "A", "word", "é", "你。", "\xff",
	}
	piece := rapid.OneOf(rapid.SampledFrom(pieces), rapid.String())
	return rapid.Custom(func(t *rapid.T) string {
		return strings.Join(rapid.SliceOf(piece).Draw(t, "pieces"), "")
	})
}

func parse(t *rapid.T, in string) *Document {
	d, err := ParseText(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPropJoinReproducesText(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := text().Draw(t, "in")
		d := parse(t, in)
		var b strings.Builder
		for _, w := range d.Words {
			b.WriteString(w.Text)
		}
		want := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, strings.ToValidUTF8(in, "�"))
		if b.String() != want {
			t.Fatalf("joined %q, want %q", b.String(), want)
		}
	})
}

func TestPropPositions(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := parse(t, text().Draw(t, "in"))
		n := d.WordCount()
		if n != len(d.Words) {
			t.Fatalf("WordCount %d != len %d", n, len(d.Words))
		}
		for i := 0; i < n; i++ {
			w, ok := d.Word(i)
			if !ok {
				t.Fatalf("Word(%d) missing", i)
			}
			if w.Text == "" || strings.IndexFunc(w.Text, unicode.IsSpace) >= 0 {
				t.Fatalf("bad word %q at %d", w.Text, i)
			}
		}
		if _, ok := d.Word(n); ok {
			t.Fatal("Word(n) ok")
		}
		if _, ok := d.Word(-1); ok {
			t.Fatal("Word(-1) ok")
		}
	})
}

func TestPropSentenceParagraphMapping(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := parse(t, text().Draw(t, "in"))
		n := d.WordCount()
		if (n == 0) != (d.SentenceCount() == 0) || (n == 0) != (d.ParagraphCount() == 0) {
			t.Fatalf("counts disagree: %d words, %d sentences, %d paragraphs", n, d.SentenceCount(), d.ParagraphCount())
		}
		checkSpans := func(kind string, count int, get func(int) (Span, bool)) {
			next := 0
			for i := 0; i < count; i++ {
				sp, ok := get(i)
				if !ok || sp.Start != next || sp.End <= sp.Start {
					t.Fatalf("%s %d = %v,%v, want to start at %d and be non-empty", kind, i, sp, ok, next)
				}
				next = sp.End
			}
			if next != n {
				t.Fatalf("%s spans end at %d, want %d", kind, next, n)
			}
		}
		checkSpans("sentence", d.SentenceCount(), d.Sentence)
		checkSpans("paragraph", d.ParagraphCount(), d.Paragraph)
		for pos := 0; pos < n; pos++ {
			s, ok1 := d.SentenceOf(pos)
			p, ok2 := d.ParagraphOf(pos)
			if !ok1 || !ok2 {
				t.Fatalf("pos %d unmapped", pos)
			}
			ss, _ := d.Sentence(s)
			ps, _ := d.Paragraph(p)
			if pos < ss.Start || pos >= ss.End || pos < ps.Start || pos >= ps.End {
				t.Fatalf("pos %d outside its spans %v %v", pos, ss, ps)
			}
			// a sentence never crosses a paragraph
			if ss.Start < ps.Start || ss.End > ps.End {
				t.Fatalf("sentence %v crosses paragraph %v", ss, ps)
			}
		}
	})
}

func TestPropDeterministic(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := text().Draw(t, "in")
		a, b := parse(t, in), parse(t, in)
		if len(a.Words) != len(b.Words) {
			t.Fatal("word counts differ")
		}
		for i := range a.Words {
			if a.Words[i] != b.Words[i] {
				t.Fatalf("word %d differs", i)
			}
		}
	})
}
