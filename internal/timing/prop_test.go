package timing

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"pgregory.net/rapid"
)

// genWord is one word with the endings the engine cares about.
func genWord() *rapid.Generator[string] {
	return rapid.SampledFrom([]string{
		"a", "word", "end.", "stop!", "why?", "comma,", "semi;", "colon:", "\"quoted,\"",
		"extraordinarily", "extraordinary.", "path/to/file.txt", "snake_case_name,", "https://example.com/a.", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "你好世界你好世界你好世界", "(paren)", "Dr.", "3.14", "é", "你好",
	})
}

// genText is n words (or a random number) joined by spaces and paragraph breaks,
// with a fenced code block now and then.
func genText(n *rapid.Generator[int]) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		count := n.Draw(t, "words")
		var b strings.Builder
		for i := 0; i < count; i++ {
			b.WriteString(genWord().Draw(t, "word"))
			switch rapid.IntRange(0, 9).Draw(t, "sep") {
			case 0:
				b.WriteString("\n\n")
			case 1:
				b.WriteString("\n\n```\ncode\n```\n\n")
			default:
				b.WriteString(" ")
			}
		}
		return b.String()
	})
}

func genConfig() *rapid.Generator[Config] {
	mult := rapid.Float64Range(1, 5)
	return rapid.Custom(func(t *rapid.T) Config {
		return Config{
			WPM:           rapid.IntRange(1, 1500).Draw(t, "wpm"),
			CommaMult:     mult.Draw(t, "comma"),
			SentenceMult:  mult.Draw(t, "sentence"),
			ParagraphMult: mult.Draw(t, "paragraph"),
			LongWordLen:   rapid.IntRange(0, 15).Draw(t, "long"),
			LongWordMult:  mult.Draw(t, "longmult"),
			PartLen:       rapid.IntRange(0, 20).Draw(t, "partlen"),
			BlockEstimate: time.Duration(rapid.IntRange(0, 30).Draw(t, "block")) * time.Second,
		}
	})
}

func mdParse(t *rapid.T, s string) *doc.Document {
	d, err := doc.ParseMarkdown(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPropRemainingNonNegativeNonIncreasing(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := mdParse(t, genText(rapid.IntRange(0, 80)).Draw(t, "text"))
		e := New(d, genConfig().Draw(t, "cfg"), NewAutoClock())
		n := d.WordCount()
		prev := e.Remaining(0)
		for pos := 0; pos <= n; pos++ {
			cur := e.Remaining(pos)
			if cur.Time < 0 || cur.Words < 0 || cur.Blocks < 0 {
				t.Fatalf("Remaining(%d) = %+v is negative", pos, cur)
			}
			if cur.Time > prev.Time || cur.Words > prev.Words || cur.Blocks > prev.Blocks {
				t.Fatalf("Remaining grew from %+v to %+v at position %d", prev, cur, pos)
			}
			if pos < n && cur.Time <= 0 {
				t.Fatalf("Remaining(%d).Time = %v with words left", pos, cur.Time)
			}
			if cur.Words != n-pos {
				t.Fatalf("Remaining(%d).Words = %d, want %d", pos, cur.Words, n-pos)
			}
			prev = cur
		}
		if prev != (Left{}) {
			t.Fatalf("Remaining(%d) = %+v, want zero at the end", n, prev)
		}
		if e.Remaining(-7) != e.Remaining(0) || e.Remaining(n+7) != e.Remaining(n) {
			t.Fatal("positions outside the text should clamp")
		}
	})
}

func TestPropPositionNeverPassesTheEnd(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := mdParse(t, genText(rapid.IntRange(0, 30)).Draw(t, "text"))
		e := New(d, genConfig().Draw(t, "cfg"), NewAutoClock())
		n := d.WordCount()
		ops := rapid.IntRange(0, 120).Draw(t, "ops")
		for i := 0; i < ops; i++ {
			before := e.Pos()
			switch rapid.IntRange(0, 2).Draw(t, "op") {
			case 0:
				pos, done, err := e.Next(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				if done != (pos >= n) {
					t.Fatalf("Next = %d, done %v with %d words", pos, done, n)
				}
				if pos < before || pos > before+1 {
					t.Fatalf("Next moved from %d to %d", before, pos)
				}
			case 1:
				e.Seek(rapid.IntRange(-1000, 1000).Draw(t, "seek"))
			case 2:
				e.SetWPM(rapid.IntRange(-100, 5000).Draw(t, "wpm"))
			}
			if p := e.Pos(); p < 0 || p > n {
				t.Fatalf("position %d outside 0..%d", p, n)
			}
		}
	})
}

func TestPropSixtyWordsAtSixtyWPM(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := genText(rapid.Just(60)).Draw(t, "text")
		d := mdParse(t, text)
		if d.WordCount() != 60 {
			t.Skipf("generated %d words", d.WordCount())
		}
		run := func(cfg Config) (time.Duration, Left) {
			clk := NewAutoClock()
			e := New(d, cfg, clk)
			want := e.Remaining(0)
			for {
				if _, done, err := e.Next(context.Background()); err != nil {
					t.Fatal(err)
				} else if done {
					break
				}
			}
			return clk.Elapsed(), want
		}

		// With no pauses, 60 words at 60 wpm take 60 seconds, to the nanosecond.
		flat := Config{WPM: 60, CommaMult: 1, SentenceMult: 1, ParagraphMult: 1, LongWordLen: 0, LongWordMult: 1}
		if got, _ := run(flat); got != 60*time.Second {
			t.Fatalf("without pauses: %v, want 60s", got)
		}

		// With the defaults the pauses only add time, and the estimate matches what
		// the clock actually measured (blocks are not waited on, so leave them out).
		cfg := DefaultConfig()
		cfg.WPM = 60
		cfg.BlockEstimate = 0
		got, rem := run(cfg)
		if got < 60*time.Second || got > secs(60*3.9) {
			t.Fatalf("with pauses: %v, want between 60s and 234s", got)
		}
		if rem.Time != got {
			t.Fatalf("Remaining(0) = %v but the run took %v", rem.Time, got)
		}
	})
}
