package doc

import (
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"pgregory.net/rapid"
)

func wordsOf(d *Document) []string {
	var out []string
	for _, w := range d.Words() {
		out = append(out, w.Text)
	}
	return out
}

func TestGrowingShowsOnlyCompleteWords(t *testing.T) {
	tests := []struct {
		name   string
		chunks []string
		want   []string
	}{
		{"nothing yet", nil, nil},
		{"partial word waits", []string{"one two th"}, []string{"one", "two"}},
		{"word completed by next chunk", []string{"one two th", "ree "}, []string{"one", "two", "three"}},
		{"newline completes a word", []string{"one\n"}, []string{"one"}},
		{"crlf split across chunks", []string{"one\r", "\ntwo "}, []string{"one", "two"}},
		{"first snapshot before a word is complete", []string{"A"}, nil},
		{"a lone no-break space is not a word", []string{"\u00a0"}, nil},
		{"blank line starts a paragraph", []string{"a b\n\nc d "}, []string{"a", "b", "c", "d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var g Growing
			for _, c := range tt.chunks {
				g.Append(c)
			}
			d := g.Snapshot()
			if !reflect.DeepEqual(wordsOf(d), tt.want) {
				t.Fatalf("words %q, want %q", wordsOf(d), tt.want)
			}
			if !d.Open() {
				t.Fatal("snapshot of an unclosed document is not open")
			}
		})
	}
}

func TestGrowingParagraphsAndSections(t *testing.T) {
	var g Growing
	g.Append("First para.\n\nSecond ")
	if n := g.Snapshot().ParagraphCount(); n != 2 {
		t.Fatalf("paragraphs %d, want 2", n)
	}
	g.Section("Next")
	g.Append("Third para here. ")
	d := g.Snapshot()
	h, ok := d.Heading(0)
	if !ok || h.Title != "Next" || h.Pos != 3 {
		t.Fatalf("heading %+v %v, want Next at word 3", h, ok)
	}
	if got := wordsOf(d); !reflect.DeepEqual(got, strings.Fields("First para. Second Third para here.")) {
		t.Fatalf("words %q", got)
	}
}

func TestGrowingCloseFinishesLastWord(t *testing.T) {
	var g Growing
	g.Append("one two")
	if n := g.Snapshot().WordCount(); n != 1 {
		t.Fatalf("before close %d words, want 1", n)
	}
	g.Close()
	g.Append("ignored")
	g.Close()
	d := g.Snapshot()
	if d.Open() || !reflect.DeepEqual(wordsOf(d), []string{"one", "two"}) {
		t.Fatalf("closed snapshot open=%v words %q", d.Open(), wordsOf(d))
	}
}

func TestGrowingSnapshotsNeverChange(t *testing.T) {
	var g Growing
	g.Append("alpha beta ")
	early := g.Snapshot()
	g.Append("gamma\n\ndelta epsilon ")
	g.Close()
	if !reflect.DeepEqual(wordsOf(early), []string{"alpha", "beta"}) || !early.Open() {
		t.Fatalf("early snapshot changed: %q open=%v", wordsOf(early), early.Open())
	}
}

func TestGrowingEqualsParseTextAnyChunking(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := text().Draw(t, "in")
		var g Growing
		for rest := in; rest != ""; {
			n := rapid.IntRange(1, len(rest)).Draw(t, "cut")
			g.Append(rest[:n])
			rest = rest[n:]
			prev := g.Snapshot().WordCount()
			if got := g.Snapshot().WordCount(); got < prev {
				t.Fatalf("words went from %d to %d", prev, got)
			}
		}
		g.Close()
		want := parse(t, in)
		got := g.Snapshot()
		if !reflect.DeepEqual(wordsOf(got), wordsOf(want)) ||
			got.SentenceCount() != want.SentenceCount() || got.ParagraphCount() != want.ParagraphCount() {
			t.Fatalf("chunked %q: %d words %d sentences %d paragraphs, ParseText %d, %d, %d",
				in, got.WordCount(), got.SentenceCount(), got.ParagraphCount(),
				want.WordCount(), want.SentenceCount(), want.ParagraphCount())
		}
	})
}

func TestGrowingWordsOnlyAppend(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := text().Draw(t, "in")
		var g Growing
		var before []string
		for rest := in; rest != ""; {
			n := rapid.IntRange(1, len(rest)).Draw(t, "cut")
			g.Append(rest[:n])
			rest = rest[n:]
			now := wordsOf(g.Snapshot())
			if len(now) < len(before) || !slices.Equal(now[:len(before)], before) {
				t.Fatalf("words %q do not begin with the earlier %q", now, before)
			}
			before = now
		}
	})
}

func TestGrowingConcurrentReaders(t *testing.T) {
	var g Growing
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			last := 0
			for last < 500 {
				d := g.Snapshot()
				for i := range d.WordCount() {
					d.WordText(i)
				}
				if d.WordCount() < last {
					t.Error("snapshot shrank")
				}
				last = d.WordCount()
			}
		}()
	}
	for range 500 {
		g.Append("word ")
	}
	g.Close()
	wg.Wait()
}
