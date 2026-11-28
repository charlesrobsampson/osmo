package convo_test

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/convo"
	"pgregory.net/rapid"
)

func TestParseNeverBreaksTheDocument(t *testing.T) {
	pieces := []string{
		"=== agent ===", "=== user id=1 decision ===", "=== bad attr ===", "=== ===",
		`{"role":"a","text":"x y. z"}`, `{"role":"b","text":""}`, `{"role":3}`, "{", "null",
		"hello world. Again.", "", "\xff", "\r",
	}
	piece := rapid.OneOf(rapid.SampledFrom(pieces), rapid.String())
	lines := rapid.SliceOf(piece)
	rapid.Check(t, func(t *rapid.T) {
		in := strings.Join(lines.Draw(t, "lines"), "\n")
		for _, f := range []convo.Format{convo.Auto, convo.Text, convo.JSONL} {
			res, err := convo.Parse(strings.NewReader(in), f)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Doc.Headings) != len(res.Turns) {
				t.Fatalf("headings %d, turns %d", len(res.Doc.Headings), len(res.Turns))
			}
			next := 0
			for i, turn := range res.Turns {
				if turn.Words.Start != next || turn.Words.End < turn.Words.Start {
					t.Fatalf("turn %d words %+v, want start %d", i, turn.Words, next)
				}
				if res.Doc.Headings[turn.Heading].Pos != turn.Words.Start {
					t.Fatalf("turn %d heading pos mismatch", i)
				}
				next = turn.Words.End
			}
			if next != res.Doc.WordCount() {
				t.Fatalf("turns cover %d words of %d", next, res.Doc.WordCount())
			}
		}
	})
}
