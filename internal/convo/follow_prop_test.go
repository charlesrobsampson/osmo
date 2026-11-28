package convo_test

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/convo"
	"pgregory.net/rapid"
)

func TestFollowerAnySplitEqualsParse(t *testing.T) {
	pieces := []string{
		"=== agent ===", "=== user id=1 decision ===", "=== bad attr ===", "=== ===",
		`{"role":"a","text":"x y. z"}`, `{"role":"b","needs_decision":false,"text":""}`, `{"role":3}`, "{",
		"hello world. Again.", "", "\xff", "\r", "café",
	}
	piece := rapid.OneOf(rapid.SampledFrom(pieces), rapid.String())
	rapid.Check(t, func(t *rapid.T) {
		in := strings.Join(rapid.SliceOf(piece).Draw(t, "lines"), "\n")
		format := rapid.SampledFrom([]convo.Format{convo.Auto, convo.Text, convo.JSONL}).Draw(t, "format")
		f := convo.NewFollower(format, nil)
		for rest := in; len(rest) > 0; {
			n := rapid.IntRange(1, len(rest)).Draw(t, "chunk")
			if err := f.Write([]byte(rest[:n])); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
			f.Result()
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		want, err := convo.Parse(strings.NewReader(in), format)
		if err != nil {
			t.Fatal(err)
		}
		sameResult(t, f.Result(), want)
	})
}
