package convo_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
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

func TestFollowerWithAdapterAnySplitEqualsParse(t *testing.T) {
	pieces := []string{
		`{"type":"user","uuid":"u1","message":{"content":"<system-reminder>x</system-reminder>hello there. Shall I?"}}`,
		`{"type":"assistant","uuid":"a1","message":{"id":"m1","content":[{"type":"thinking","thinking":"hm"}]}}`,
		`{"type":"assistant","uuid":"a2","message":{"id":"m1","content":[{"type":"text","text":"# Title\n\nbody"}]}}`,
		`{"type":"assistant","uuid":"a3","message":{"id":"m1","content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","uuid":"u2","message":{"content":[{"type":"tool_result","content":"a b\n\nc"}]}}`,
		`{"type":"summary"}`, `{"type":"mystery"}`, `{"type":"user","message":{"content":7}}`, "not json", "{", "", "\r",
	}
	patterns := []*regexp.Regexp{regexp.MustCompile(`\?\s*$`)}
	rapid.Check(t, func(t *rapid.T) {
		in := strings.Join(rapid.SliceOf(rapid.SampledFrom(pieces)).Draw(t, "lines"), "\n")
		show := rapid.SampledFrom([]convo.Show{convo.ShowText, convo.ShowTools, convo.ShowAll}).Draw(t, "show")
		opts := convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}, Show: convo.ShowText, Patterns: patterns}
		f, _ := convo.NewFollowerWith(opts)
		for rest := in; len(rest) > 0; {
			n := rapid.IntRange(1, len(rest)).Draw(t, "chunk")
			if err := f.Write([]byte(rest[:n])); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
			if rapid.Bool().Draw(t, "change show") {
				f.SetShow(rapid.SampledFrom([]convo.Show{convo.ShowText, convo.ShowTools, convo.ShowAll}).Draw(t, "other show"))
			}
			f.Result()
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		f.SetShow(show)
		opts.Show = show
		want, err := convo.ParseWith(strings.NewReader(in), opts)
		if err != nil {
			t.Fatal(err)
		}
		sameResult(t, f.Result(), want)
		if f.Result().Skipped() != want.Skipped() || f.Result().Adapter() != want.Adapter() {
			t.Fatalf("skipped %d and adapter %q, want %d and %q", f.Result().Skipped(), f.Result().Adapter(), want.Skipped(), want.Adapter())
		}
	})
}
