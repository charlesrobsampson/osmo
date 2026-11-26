package timing

import (
	"context"
	"testing"
	"time"
)

// step is where the engine stands after one Next call.
type step struct {
	pos, part int
	elapsed   time.Duration
}

func walk(t *testing.T, e *Engine, clk *FakeClock, calls int) []step {
	t.Helper()
	var out []step
	for i := 0; i < calls; i++ {
		pos, _, err := e.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, step{pos, e.Part(), clk.Elapsed()})
	}
	return out
}

func partConfig(partLen int) Config {
	cfg := DefaultConfig()
	cfg.WPM = 60
	cfg.PartLen = partLen
	return cfg
}

func TestPartsAreSteppedThroughOneAtATime(t *testing.T) {
	// "path/" and "file." are 5 cells: 5/6 of a word. "to/" and "txt" are 3 cells,
	// under the half-word floor.
	cases := []struct {
		name    string
		text    string
		partLen int
		want    []step
	}{
		{"parts then the next word", "see path/to/file.txt now", 14, []step{
			{1, 0, secs(1)},
			{1, 1, secs(1) + 833333333},
			{1, 2, secs(1) + 833333333 + secs(0.5)},
			{1, 3, secs(1) + 2*833333333 + secs(0.5)},
			{2, 0, secs(1) + 2*833333333 + secs(1)},
		}},
		{"whole is one flash with the long word delay", "see path/to/file.txt now", 0, []step{
			{1, 0, secs(1)},
			{2, 0, secs(2.3)},
		}},
		{"a word that is not long is one step", "see and/or now", 14, []step{
			{1, 0, secs(1)},
			{2, 0, secs(2.0)},
		}},
		{"the pause of a comma falls on the last part, which counts its comma: 4 cells", "path/to/file.txt, now", 14, []step{
			{0, 1, 833333333},
			{0, 2, 833333333 + secs(0.5)},
			{0, 3, 2*833333333 + secs(0.5)},
			{1, 0, 2*833333333 + secs(0.5) + secs(1)},
		}},
		{"the pause of a paragraph end falls on the last part", "path/to/file.txt", 14, []step{
			{0, 1, 833333333},
			{0, 2, 833333333 + secs(0.5)},
			{0, 3, 2*833333333 + secs(0.5)},
			{1, 0, 2*833333333 + secs(0.5) + secs(1.5)},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clk := NewAutoClock()
			e := New(mustParse(t, c.text), partConfig(c.partLen), clk)
			if got := walk(t, e, clk, len(c.want)); !equalSteps(got, c.want) {
				t.Errorf("steps = %+v, want %+v", got, c.want)
			}
		})
	}
}

func equalSteps(a, b []step) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDelayOfAWordInPartsIsTheSumOfItsParts(t *testing.T) {
	e := New(mustParse(t, "see path/to/file.txt now"), partConfig(14), NewAutoClock())
	if got, want := e.Delay(1), 2*833333333*time.Nanosecond+secs(1); got != want {
		t.Errorf("Delay(1) = %v, want %v", got, want)
	}
	if got, want := e.Remaining(0).Time, secs(1)+e.Delay(1)+e.Delay(2); got != want {
		t.Errorf("Remaining(0) = %v, want %v", got, want)
	}
}

func TestSeekStartsAWordAtItsFirstPart(t *testing.T) {
	clk := NewAutoClock()
	e := New(mustParse(t, "path/to/file.txt now"), partConfig(14), clk)
	walk(t, e, clk, 2)
	if e.Part() != 2 {
		t.Fatalf("part = %d, want 2", e.Part())
	}
	e.Seek(0)
	if e.Part() != 0 {
		t.Errorf("part after Seek = %d, want 0", e.Part())
	}
}

func TestCancelInsideAPartKeepsTheShareSpent(t *testing.T) {
	clk := NewFakeClock()
	e := New(mustParse(t, "path/to/file.txt now"), partConfig(14), clk)
	ctx, cancel := context.WithCancel(context.Background())
	res := runNext(ctx, e)
	clk.WaitCreated(1)
	clk.Advance(333333333) // 40% of the first part
	cancel()
	if r := <-res; r.err != context.Canceled || r.pos != 0 || e.Part() != 0 {
		t.Fatalf("Next = %+v, part %d", r, e.Part())
	}
	res = runNext(context.Background(), e)
	clk.WaitCreated(2)
	if got := clk.Pending(); len(got) != 1 || got[0] != 500000000 {
		t.Fatalf("pending = %v, want [500ms]", got)
	}
	clk.Advance(500000000)
	if r := <-res; r.pos != 0 || r.done || e.Part() != 1 {
		t.Errorf("Next = %+v, part %d; want the second part of word 0", r, e.Part())
	}
}

func TestSwitchingToWholeInsideAWordDropsThePart(t *testing.T) {
	clk := NewAutoClock()
	e := New(mustParse(t, "path/to/file.txt now"), partConfig(14), clk)
	walk(t, e, clk, 2)
	cfg := e.Config()
	cfg.PartLen = 0
	e.SetConfig(cfg)
	if e.Part() != 0 || e.Pos() != 0 {
		t.Errorf("position %d part %d, want 0 and 0", e.Pos(), e.Part())
	}
}
