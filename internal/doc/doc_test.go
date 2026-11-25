package doc

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

// sentences renders each sentence as its words joined by single spaces.
func sentences(d *Document) []string {
	var out []string
	for i := 0; i < d.SentenceCount(); i++ {
		sp, _ := d.Sentence(i)
		var ws []string
		for p := sp.Start; p < sp.End; p++ {
			w, _ := d.Word(p)
			ws = append(ws, w.Text)
		}
		out = append(out, strings.Join(ws, " "))
	}
	return out
}

func TestParseText(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		sents []string
		paras int
	}{
		{"plain", "Hello world. How are you?", []string{"Hello world.", "How are you?"}, 1},
		{"exclaim", "Run! Now.", []string{"Run!", "Now."}, 1},
		{"comma", "One, two, three.", []string{"One, two, three."}, 1},
		{"ellipsis lower next", "Wait... what? No!", []string{"Wait... what?", "No!"}, 1},
		{"ellipsis capital next", "Well... Fine.", []string{"Well...", "Fine."}, 1},
		{"ellipsis char", "Well… Fine.", []string{"Well…", "Fine."}, 1},
		{"straight quotes", `He said, "Stop." Then left.`, []string{`He said, "Stop."`, "Then left."}, 1},
		{"curly quotes", "“Stop.” Then left.", []string{"“Stop.”", "Then left."}, 1},
		{"quote then lower", `"Stop," he said.`, []string{`"Stop," he said.`}, 1},
		{"brackets", "(See above.) Next.", []string{"(See above.)", "Next."}, 1},
		{"em-dash unspaced splits", "It was—well—done. Yes.", []string{"It was— well— done.", "Yes."}, 1},
		{"em-dash spaced", "A — Bee. C.", []string{"A — Bee.", "C."}, 1},
		{"em-dash leading", "—Yes. No.", []string{"—Yes.", "No."}, 1},
		{"url inside sentence", "Go to https://example.com/a.b now. Done.", []string{"Go to https://example.com/a.b now.", "Done."}, 1},
		{"url ends sentence", "Visit www.example.com. Then go.", []string{"Visit www.example.com.", "Then go."}, 1},
		{"url scheme ends sentence", "See https://example.com/a. Then go.", []string{"See https://example.com/a.", "Then go."}, 1},
		{"initialism no break", "We moved to the U.S. Then we left.", []string{"We moved to the U.S. Then we left."}, 1},
		{"lone dot", ".", []string{"."}, 1},
		{"abbrev e.g.", "Use fruit, e.g. Apples. Dr. Smith agrees.", []string{"Use fruit, e.g. Apples.", "Dr. Smith agrees."}, 1},
		{"abbrev i.e. etc.", "Tools, i.e. a saw, etc. Then rest.", []string{"Tools, i.e. a saw, etc. Then rest."}, 1},
		{"abbrev case", "See FIG. Two.", []string{"See FIG. Two."}, 1},
		{"initial", "J. R. R. Tolkien wrote.", []string{"J. R. R. Tolkien wrote."}, 1},
		{"dotted initials", "J.R.R. Tolkien wrote.", []string{"J.R.R. Tolkien wrote."}, 1},
		{"decimal", "Pi is 3.14. Next.", []string{"Pi is 3.14.", "Next."}, 1},
		{"question lower next", "Really? yes.", []string{"Really? yes."}, 1},
		{"non-ascii", "Café déjà vu. Ça va?", []string{"Café déjà vu.", "Ça va?"}, 1},
		{"cjk one token", "你好。世界！", []string{"你好。世界！"}, 1},
		{"cjk spaced", "你好。 世界！", []string{"你好。", "世界！"}, 1},
		{"emoji", "Hi \U0001F44B. Go.", []string{"Hi \U0001F44B.", "Go."}, 1},
		{"greek lower next", "Το. αβ.", []string{"Το. αβ."}, 1},
		{"single newline", "A\nB.", []string{"A B."}, 1},
		{"crlf paragraphs", "A b.\r\n\r\nC d.", []string{"A b.", "C d."}, 2},
		{"many blank lines", "A\n\n\n\nB", []string{"A", "B"}, 2},
		{"blank line with spaces", "A\n  \t \nB", []string{"A", "B"}, 2},
		{"cr only", "A\r\rB", []string{"A", "B"}, 2},
		{"paragraph ends sentence", "One\n\nTwo three", []string{"One", "Two three"}, 2},
		{"lower start next paragraph", "One.\n\nlower", []string{"One.", "lower"}, 2},
		{"surrounding whitespace", "  \n Hi there \n\n", []string{"Hi there"}, 1},
		{"tabs and nbsp", "a\tb c d", []string{"a b c d"}, 1},
		{"invalid utf8", "a\xffb c", []string{"a�b c"}, 1},
		{"empty", "", nil, 0},
		{"whitespace only", " \n\n\t \r\n", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := ParseText(strings.NewReader(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			got := sentences(d)
			if strings.Join(got, "\n") != strings.Join(tt.sents, "\n") || len(got) != len(tt.sents) {
				t.Errorf("sentences = %q, want %q", got, tt.sents)
			}
			if d.ParagraphCount() != tt.paras {
				t.Errorf("paragraphs = %d, want %d", d.ParagraphCount(), tt.paras)
			}
		})
	}
}

func TestParagraphOfWords(t *testing.T) {
	d, err := ParseText(strings.NewReader("a b.\n\nc dd. E f."))
	if err != nil {
		t.Fatal(err)
	}
	if d.WordCount() != 6 {
		t.Fatalf("WordCount = %d, want 6", d.WordCount())
	}
	wantPara := []int{0, 0, 1, 1, 1, 1}
	wantSent := []int{0, 0, 1, 1, 2, 2}
	for i := range wantPara {
		if p, ok := d.ParagraphOf(i); !ok || p != wantPara[i] {
			t.Errorf("ParagraphOf(%d) = %d,%v want %d", i, p, ok, wantPara[i])
		}
		if s, ok := d.SentenceOf(i); !ok || s != wantSent[i] {
			t.Errorf("SentenceOf(%d) = %d,%v want %d", i, s, ok, wantSent[i])
		}
	}
	if sp, ok := d.Paragraph(1); !ok || sp != (Span{2, 6}) {
		t.Errorf("Paragraph(1) = %v,%v", sp, ok)
	}
}

func TestOutOfRange(t *testing.T) {
	d, _ := ParseText(strings.NewReader("a b"))
	for _, pos := range []int{-1, 2, 100} {
		if _, ok := d.Word(pos); ok {
			t.Errorf("Word(%d) ok", pos)
		}
		if _, ok := d.SentenceOf(pos); ok {
			t.Errorf("SentenceOf(%d) ok", pos)
		}
		if _, ok := d.ParagraphOf(pos); ok {
			t.Errorf("ParagraphOf(%d) ok", pos)
		}
	}
	for _, i := range []int{-1, 1, 5} {
		if _, ok := d.Sentence(i); ok {
			t.Errorf("Sentence(%d) ok", i)
		}
		if _, ok := d.Paragraph(i); ok {
			t.Errorf("Paragraph(%d) ok", i)
		}
	}
	e, _ := ParseText(strings.NewReader(""))
	if e.WordCount() != 0 {
		t.Error("empty has words")
	}
	if _, ok := e.Word(0); ok {
		t.Error("empty Word(0) ok")
	}
}

func TestReadError(t *testing.T) {
	boom := errors.New("boom")
	if _, err := ParseText(iotest.ErrReader(boom)); !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
}
