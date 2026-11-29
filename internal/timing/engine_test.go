package timing

import (
	"context"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/doc"
)

func mustParse(t testing.TB, s string) *doc.Document {
	t.Helper()
	d, err := doc.ParseText(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// secs makes a duration from fractional seconds, rounded to the nanosecond.
func secs(f float64) time.Duration { return time.Duration(f*1e9 + 0.5) }

func TestDelay(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		mod  func(*Config)
		want time.Duration
	}{
		{"plain word", "one two three", 0, nil, secs(1)},
		{"comma", "one, two three", 0, nil, secs(1.5)},
		{"semicolon", "one; two three", 0, nil, secs(1.75)},
		{"colon", "one: two three", 0, nil, secs(1.75)},
		{"em-dash", "one— two three", 0, nil, secs(1.5)},
		{"comma inside closing quote", "\"one,\" two three", 0, nil, secs(1.5)},
		{"period", "one. Two three", 0, nil, secs(2)},
		{"question mark", "one? Two three", 0, nil, secs(2)},
		{"exclamation", "one! Two three", 0, nil, secs(2)},
		{"period inside closing quote", "He said \"stop.\" Then left", 2, nil, secs(2)},
		{"abbreviation is not a sentence end", "Dr. Smith left", 0, nil, secs(1)},
		{"paragraph end", "one two.\n\nThree four", 1, nil, secs(3)},
		{"paragraph end without punctuation", "one two\n\nThree four", 1, nil, secs(3)},
		{"last word of the text", "one two three", 2, nil, secs(3)},
		{"long word", "extraordinarily big", 0, nil, secs(1.3)},
		{"long word with comma", "extraordinarily, big", 0, nil, secs(1.95)},
		{"long word ending a sentence", "extraordinary. Big", 0, nil, secs(2.6)},
		{"long word ending a paragraph", "one extraordinary.\n\nBig", 1, nil, secs(3.9)},
		{"nine letters is long", "abcdefghi x", 0, nil, secs(1.3)},
		{"eight letters is not", "abcdefgh x", 0, nil, secs(1)},
		{"punctuation does not make a word long", "(abcdefg), x", 0, nil, secs(1.5)},
		{"120 wpm", "one two", 0, func(c *Config) { c.WPM = 120 }, secs(0.5)},
		{"300 wpm", "one two", 0, func(c *Config) { c.WPM = 300 }, secs(0.2)},
		{"custom comma multiplier", "one, two", 0, func(c *Config) { c.CommaMult = 2.5 }, secs(2.5)},
		{"multiplier below 1 is 1", "one, two", 0, func(c *Config) { c.CommaMult = 0.5 }, secs(1)},
		{"long words switched off", "extraordinarily big", 0, func(c *Config) { c.LongWordLen = 0 }, secs(1)},
		{"wpm too low is clamped", "one two", 0, func(c *Config) { c.WPM = -4 }, time.Minute / MinWPM},
		{"wpm too high is clamped", "one two", 0, func(c *Config) { c.WPM = 1 << 30 }, time.Minute / MaxWPM},
		{"before the start", "one two", -1, nil, 0},
		{"past the end", "one two", 2, nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.WPM = 60
			if c.mod != nil {
				c.mod(&cfg)
			}
			e := New(mustParse(t, c.text), cfg, NewFakeClock())
			if got := e.Delay(c.pos); got != c.want {
				t.Errorf("Delay(%d) = %v, want %v", c.pos, got, c.want)
			}
		})
	}
}

func TestEmptyDocument(t *testing.T) {
	e := New(mustParse(t, ""), DefaultConfig(), NewAutoClock())
	pos, done, err := e.Next(context.Background())
	if pos != 0 || !done || err != nil {
		t.Errorf("Next = %d, %v, %v; want 0, true, nil", pos, done, err)
	}
	if got := e.Remaining(0); got != (Left{}) {
		t.Errorf("Remaining(0) = %+v, want zero", got)
	}
	if e := New(nil, DefaultConfig(), NewAutoClock()); e.Remaining(0) != (Left{}) {
		t.Error("nil document should behave as an empty one")
	}
}

func TestNextWalksTheText(t *testing.T) {
	clk := NewAutoClock()
	cfg := DefaultConfig()
	cfg.WPM = 60
	e := New(mustParse(t, "one, two three"), cfg, clk)
	wantPos := []int{1, 2, 3}
	wantTime := []time.Duration{secs(1.5), secs(2.5), secs(5.5)}
	for i := range wantPos {
		pos, done, err := e.Next(context.Background())
		if err != nil || pos != wantPos[i] || done != (i == 2) {
			t.Fatalf("step %d: Next = %d, %v, %v", i, pos, done, err)
		}
		if got := clk.Elapsed(); got != wantTime[i] {
			t.Errorf("step %d: elapsed %v, want %v", i, got, wantTime[i])
		}
	}
	// At the end Next does not wait and does not move.
	pos, done, _ := e.Next(context.Background())
	if pos != 3 || !done || clk.Elapsed() != wantTime[2] {
		t.Errorf("past the end: pos %d, done %v, elapsed %v", pos, done, clk.Elapsed())
	}
}

type nextResult struct {
	pos  int
	done bool
	err  error
}

func runNext(ctx context.Context, e *Engine) <-chan nextResult {
	ch := make(chan nextResult, 1)
	go func() {
		p, d, err := e.Next(ctx)
		ch <- nextResult{p, d, err}
	}()
	return ch
}

func TestSpeedChangeMidRun(t *testing.T) {
	clk := NewFakeClock()
	cfg := DefaultConfig()
	cfg.WPM = 60
	e := New(mustParse(t, "one two three"), cfg, clk)

	res := runNext(context.Background(), e)
	clk.WaitCreated(1)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(1) {
		t.Fatalf("pending = %v, want [1s]", got)
	}
	clk.Advance(secs(0.4)) // 40% of the word has been shown
	e.SetWPM(120)          // twice as fast: 60% of 0.5 s is left
	clk.WaitCreated(2)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(0.3) {
		t.Fatalf("after speed-up pending = %v, want [300ms]", got)
	}
	e.SetWPM(30) // half speed: 60% of 2 s
	clk.WaitCreated(3)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(1.2) {
		t.Fatalf("after slow-down pending = %v, want [1.2s]", got)
	}
	clk.Advance(secs(1.2))
	if r := <-res; r.pos != 1 || r.done || r.err != nil {
		t.Fatalf("Next = %+v, want position 1", r)
	}

	// The next word starts fresh at the new speed.
	res = runNext(context.Background(), e)
	clk.WaitCreated(4)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(2) {
		t.Fatalf("next word pending = %v, want [2s]", got)
	}
	clk.Advance(secs(2))
	<-res
}

func TestSpeedChangeWhenIdle(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WPM = 60
	e := New(mustParse(t, "one two"), cfg, NewAutoClock())
	e.SetWPM(120)
	if got := e.Delay(0); got != secs(0.5) {
		t.Errorf("Delay(0) = %v, want 500ms", got)
	}
	if e.Config().WPM != 120 {
		t.Errorf("Config().WPM = %d, want 120", e.Config().WPM)
	}
}

func TestCancelKeepsProgress(t *testing.T) {
	clk := NewFakeClock()
	cfg := DefaultConfig()
	cfg.WPM = 60
	e := New(mustParse(t, "one two three"), cfg, clk)

	ctx, cancel := context.WithCancel(context.Background())
	res := runNext(ctx, e)
	clk.WaitCreated(1)
	clk.Advance(secs(0.4))
	cancel()
	if r := <-res; r.err != context.Canceled || r.pos != 0 || r.done {
		t.Fatalf("Next = %+v, want position 0 and context.Canceled", r)
	}

	// Resuming waits only for what is left of the word.
	res = runNext(context.Background(), e)
	clk.WaitCreated(2)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(0.6) {
		t.Fatalf("resumed pending = %v, want [600ms]", got)
	}
	clk.Advance(secs(0.6))
	if r := <-res; r.pos != 1 {
		t.Fatalf("Next = %+v, want position 1", r)
	}
}

func TestSeekDuringWait(t *testing.T) {
	clk := NewFakeClock()
	cfg := DefaultConfig()
	cfg.WPM = 60
	e := New(mustParse(t, "one two three four"), cfg, clk)
	res := runNext(context.Background(), e)
	clk.WaitCreated(1)
	clk.Advance(secs(0.5))
	e.Seek(2) // the wait restarts on word 2 with its whole delay
	clk.WaitCreated(2)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(1) {
		t.Fatalf("pending = %v, want [1s]", got)
	}
	clk.Advance(secs(1))
	if r := <-res; r.pos != 3 || r.done {
		t.Fatalf("Next = %+v, want position 3", r)
	}
}

func TestSeekClamps(t *testing.T) {
	e := New(mustParse(t, "one two"), DefaultConfig(), NewAutoClock())
	for _, c := range []struct{ in, want int }{{-5, 0}, {1, 1}, {2, 2}, {99, 2}} {
		e.Seek(c.in)
		if got := e.Pos(); got != c.want {
			t.Errorf("Seek(%d): Pos = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestRemaining(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WPM = 60
	md := "one two.\n\n```\ncode\n```\n\nthree four\n\n```\nmore\n```\n"
	d, err := doc.ParseMarkdown(strings.NewReader(md))
	if err != nil {
		t.Fatal(err)
	}
	if d.WordCount() != 4 || d.BlockCount() != 2 {
		t.Fatalf("test document: %d words, %d blocks", d.WordCount(), d.BlockCount())
	}
	e := New(d, cfg, NewFakeClock())
	// delays: one 1s, two. 3s (paragraph end), three 1s, four 3s (paragraph end)
	cases := []struct {
		pos  int
		want Left
	}{
		{0, Left{4, 2, secs(8 + 20)}},
		{1, Left{3, 2, secs(7 + 20)}},
		{2, Left{2, 2, secs(4 + 20)}}, // the first block comes right before word 2
		{3, Left{1, 1, secs(3 + 10)}}, // the first block is behind us; the one after the last word is ahead
		{4, Left{0, 0, 0}},            // at the end nothing is left
		{-3, Left{4, 2, secs(8 + 20)}},
		{40, Left{0, 0, 0}},
	}
	for _, c := range cases {
		if got := e.Remaining(c.pos); got != c.want {
			t.Errorf("Remaining(%d) = %+v, want %+v", c.pos, got, c.want)
		}
	}
	cfg.BlockEstimate = 4 * time.Second
	e.SetConfig(cfg)
	if got, want := e.Remaining(0), (Left{4, 2, secs(8 + 8)}); got != want {
		t.Errorf("with a 4s block estimate Remaining(0) = %+v, want %+v", got, want)
	}
	e.SetWPM(120)
	if got, want := e.Remaining(0), (Left{4, 2, secs(4 + 8)}); got != want {
		t.Errorf("at 120 wpm Remaining(0) = %+v, want %+v", got, want)
	}
}

func TestGrowKeepsPositionAndSpentDelay(t *testing.T) {
	clk := NewFakeClock()
	cfg := DefaultConfig()
	cfg.WPM = 60
	e := New(mustParse(t, "one two"), cfg, clk)
	e.Seek(1)

	res := runNext(context.Background(), e)
	clk.WaitCreated(1)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(3) { // the last word of a text ends its paragraph
		t.Fatalf("pending = %v, want [3s]", got)
	}
	clk.Advance(secs(1.5)) // half of it is spent
	e.Grow(mustParse(t, "one two three four"))
	clk.WaitCreated(2)
	// Word 1 is no longer last: its delay is 1 s and half of that is left.
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(0.5) {
		t.Fatalf("after Grow pending = %v, want [500ms]", got)
	}
	if e.Pos() != 1 {
		t.Fatalf("Pos = %d, want 1", e.Pos())
	}
	clk.Advance(secs(0.5))
	if r := <-res; r.pos != 2 || r.done {
		t.Fatalf("Next = %+v, want position 2 and not done", r)
	}
	if left := e.Remaining(2); left.Words != 2 {
		t.Fatalf("Remaining(2).Words = %d, want 2", left.Words)
	}
}

func TestGrowWhenIdle(t *testing.T) {
	e := New(mustParse(t, "one two"), DefaultConfig(), NewAutoClock())
	e.Seek(2) // at the end
	e.Grow(mustParse(t, "one two three"))
	if e.Pos() != 2 {
		t.Fatalf("Pos = %d, want 2", e.Pos())
	}
	// "three" is a word to read now, not the end of the text.
	if pos, _, _ := e.Next(context.Background()); pos != 3 {
		t.Fatalf("Next = %d, want 3", pos)
	}
	if e.Pos() != 3 {
		t.Fatalf("Pos = %d, want 3", e.Pos())
	}
}

func BenchmarkGrow(b *testing.B) {
	text := strings.Repeat("some words in a turn. ", 10)
	var small, big strings.Builder
	for i := 0; i < 10000; i++ {
		small.WriteString(text + "\n\n")
	}
	big.WriteString(small.String() + text)
	d1, d2 := mustParse(b, small.String()), mustParse(b, big.String())
	e := New(d1, DefaultConfig(), NewAutoClock())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Grow(d2)
	}
}

func growing(t testing.TB, chunks ...string) (*doc.Growing, *doc.Document) {
	t.Helper()
	g := &doc.Growing{}
	for _, c := range chunks {
		g.Append(c)
	}
	return g, g.Snapshot()
}

func TestOpenDocumentStopsAtItsLastWord(t *testing.T) {
	clk := NewFakeClock()
	cfg := DefaultConfig()
	cfg.WPM = 60
	g, d := growing(t, "one two three ")
	e := New(d, cfg, clk)

	for want := 1; want <= 2; want++ {
		res := runNext(context.Background(), e)
		clk.WaitCreated(want)
		clk.Advance(secs(1))
		if r := <-res; r.pos != want || r.done || r.err != nil {
			t.Fatalf("Next = %+v, want position %d", r, want)
		}
	}
	// "three" is last, and nothing says it ends a sentence: it is shown for 1 s, not 3.
	res := runNext(context.Background(), e)
	clk.WaitCreated(3)
	if got := clk.Pending(); len(got) != 1 || got[0] != secs(1) {
		t.Fatalf("pending = %v, want [1s]", got)
	}
	clk.Advance(secs(1))
	if r := <-res; r.pos != 2 || r.done || r.err != ErrAtHead {
		t.Fatalf("Next = %+v, want ErrAtHead at position 2", r)
	}
	// Asking again does not wait again and does not move.
	if pos, done, err := e.Next(context.Background()); pos != 2 || done || err != ErrAtHead {
		t.Fatalf("Next again = %d %v %v, want ErrAtHead at 2", pos, done, err)
	}

	g.Append("four five ")
	e.Grow(g.Snapshot())
	res = runNext(context.Background(), e)
	if r := <-res; r.pos != 3 || r.done || r.err != nil {
		t.Fatalf("after words came Next = %+v, want position 3 at once", r)
	}
	if e.Pos() != 3 {
		t.Fatalf("Pos = %d, want 3", e.Pos())
	}
}

func TestClosingEndsTheWaitAtTheHead(t *testing.T) {
	g, d := growing(t, "one two ")
	e := New(d, DefaultConfig(), NewAutoClock())
	e.Next(context.Background())
	if _, _, err := e.Next(context.Background()); err != ErrAtHead {
		t.Fatalf("err = %v, want ErrAtHead", err)
	}
	g.Close()
	e.Grow(g.Snapshot())
	if pos, done, err := e.Next(context.Background()); pos != 2 || !done || err != nil {
		t.Fatalf("Next after close = %d %v %v, want done at 2", pos, done, err)
	}
}

func TestOpenDocumentEndsASentenceByItsOwnText(t *testing.T) {
	cases := []struct {
		name string
		text string
		want time.Duration
	}{
		{"no punctuation", "one two ", secs(1)},
		{"comma", "one two, ", secs(1.5)},
		{"full stop", "one two. ", secs(2)},
		{"full stop in a quote", "one \"two.\" ", secs(2)},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, d := growing(t, tt.text)
			cfg := DefaultConfig()
			cfg.WPM = 60
			if got := New(d, cfg, NewAutoClock()).Delay(1); got != tt.want {
				t.Fatalf("delay of the last word = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOpenDocumentPositionNeverRunsAheadOrBack(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		g := &doc.Growing{}
		g.Append("a ")
		e := New(g.Snapshot(), DefaultConfig(), NewAutoClock())
		last := 0
		for range rapid.IntRange(1, 40).Draw(t, "steps") {
			switch rapid.IntRange(0, 2).Draw(t, "step") {
			case 0:
				g.Append(strings.Repeat("w ", rapid.IntRange(1, 4).Draw(t, "n")))
				e.Grow(g.Snapshot())
			default:
				pos, done, err := e.Next(context.Background())
				if done || (err != nil && err != ErrAtHead) {
					t.Fatalf("Next = %d %v %v on an open document", pos, done, err)
				}
				if pos < last || pos >= e.Remaining(0).Words {
					t.Fatalf("position %d after %d, with %d words", pos, last, e.Remaining(0).Words)
				}
				last = pos
			}
		}
	})
}
