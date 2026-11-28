package timing

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/cells"
	"pgregory.net/rapid"
)

func TestPropTokenTimeIsBounded(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := mdParse(t, genText(rapid.IntRange(1, 40)).Draw(t, "text"))
		cfg := genConfig().Draw(t, "cfg")
		cfg.PartLen = rapid.IntRange(2, 20).Draw(t, "partLen")
		e := New(d, cfg, NewAutoClock())
		cfg = e.Config()
		base := float64(time.Minute) / float64(cfg.WPM)
		pause := math.Max(cfg.CommaMult, math.Max(cfg.SentenceMult, cfg.ParagraphMult))
		for pos, w := range d.Words() {
			parts := cells.Parts(w.Text, cfg.PartLen)
			if len(parts) == 1 {
				continue
			}
			total := 0
			for _, p := range parts {
				total += cells.Width(p.Text)
			}
			slack := float64(len(parts)) // a nanosecond of rounding per part
			hi := base*pause*(float64(total)/partRefCells+0.5*float64(len(parts))) + slack
			lo := base*0.5*float64(len(parts)) - slack
			if got := float64(e.Delay(pos)); got > hi || got < lo {
				t.Fatalf("%q in %d parts takes %v, outside [%v, %v]", w.Text, len(parts),
					time.Duration(got), time.Duration(lo), time.Duration(hi))
			}
		}
	})
}

func TestPropEstimateAddsUpWithParts(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := mdParse(t, genText(rapid.IntRange(0, 40)).Draw(t, "text"))
		cfg := genConfig().Draw(t, "cfg")
		cfg.BlockEstimate = 0
		cfg.PartLen = rapid.IntRange(0, 20).Draw(t, "partLen")
		clk := NewAutoClock()
		e := New(d, cfg, clk)
		want := e.Remaining(0).Time
		for {
			pos, done, err := e.Next(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if p := e.Part(); p < 0 || (done && p != 0) {
				t.Fatalf("part %d at position %d", p, pos)
			}
			if done {
				break
			}
		}
		if clk.Elapsed() != want {
			t.Fatalf("the run took %v, Remaining(0) said %v", clk.Elapsed(), want)
		}
	})
}

func TestPropWholeTimingIgnoresParts(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		d := mdParse(t, genText(rapid.IntRange(0, 40)).Draw(t, "text"))
		cfg := genConfig().Draw(t, "cfg")
		cfg.PartLen = 0
		e := New(d, cfg, NewAutoClock())
		pauses := e.Config().pauses(d)
		for pos := range d.Words() {
			if got := e.Delay(pos); got != e.Config().delay(d, pos, pauses[pos]) {
				t.Fatalf("Delay(%d) = %v with parts off", pos, got)
			}
		}
		e.Seek(0)
		if pos, _, _ := e.Next(context.Background()); d.WordCount() > 0 && (pos != 1 || e.Part() != 0) {
			t.Fatalf("Next = %d, part %d; want a whole word step", pos, e.Part())
		}
	})
}
