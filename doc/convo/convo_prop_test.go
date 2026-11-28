package convo_test

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"pgregory.net/rapid"
)

func TestParseNeverBreaksTheDocument(t *testing.T) {
	pieces := []string{
		"=== agent ===", "=== user id=1 decision ===", "=== bad attr ===", "=== ===",
		`{"role":"a","text":"x y. z"}`, `{"role":"b","text":""}`, `{"role":3}`, "{", "null",
		"hello world. Again.", "", "\xff", "\r",
		"# Title", "###### Deep", "```", "~~~go", "| a | b |", "|---|---|", "- item", "![i](x.png)", "> quote", "---", "<!--",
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
			turnHeadings := 0
			for _, h := range res.Doc().Headings() {
				if h.Level == 1 {
					turnHeadings++
				}
			}
			if turnHeadings != len(res.Turns()) {
				t.Fatalf("level-1 headings %d, turns %d", turnHeadings, len(res.Turns()))
			}
			for i, h := range res.Doc().Headings() {
				if i > 0 && h.Pos < headingOf(t, res.Doc(), i-1).Pos {
					t.Fatalf("heading %d out of position order", i)
				}
				if h.Level < 1 || h.Level > 6 || h.Parent >= i || (h.Parent >= 0 && headingOf(t, res.Doc(), h.Parent).Level >= h.Level) {
					t.Fatalf("heading %d = %+v has a bad level or parent", i, h)
				}
				if h.Pos < 0 || h.Pos > res.Doc().WordCount() {
					t.Fatalf("heading %d position %d outside document", i, h.Pos)
				}
			}
			prevBlock := 0
			for i, b := range res.Doc().Blocks() {
				if b.Pos < prevBlock || b.Pos > res.Doc().WordCount() {
					t.Fatalf("block %d position %d out of order or range", i, b.Pos)
				}
				prevBlock = b.Pos
			}
			next := 0
			for i, turn := range res.Turns() {
				if turn.Words.Start != next || turn.Words.End < turn.Words.Start {
					t.Fatalf("turn %d words %+v, want start %d", i, turn.Words, next)
				}
				if headingOf(t, res.Doc(), turn.Heading).Pos != turn.Words.Start {
					t.Fatalf("turn %d heading pos mismatch", i)
				}
				next = turn.Words.End
			}
			if next != res.Doc().WordCount() {
				t.Fatalf("turns cover %d words of %d", next, res.Doc().WordCount())
			}
		}
	})
}

func TestUnbalancedMarkupEndsWithItsTurn(t *testing.T) {
	openers := []string{"```", "~~~go", "| a | b |\n|---|---|", "<!--", "<div>", "> quote", "- item", "    indented", "[x](", "**bold", "`code", "# Heading"}
	opener := rapid.SampledFrom(openers)
	body := rapid.SliceOf(rapid.SampledFrom([]string{"words here.", "", "more", "# H", "---", "|", "```"}))
	rapid.Check(t, func(t *rapid.T) {
		first := opener.Draw(t, "opener") + "\n" + strings.Join(body.Draw(t, "body"), "\n")
		next := "=== user ===\nAfter these words. Done.\n"
		for _, in := range []string{"=== agent ===\n" + first + "\n" + next, "=== agent ===\n" + next} {
			res, err := convo.Parse(strings.NewReader(in), convo.Text)
			if err != nil {
				t.Fatal(err)
			}
			last := res.Turns()[len(res.Turns())-1]
			var got []string
			for i := last.Words.Start; i < last.Words.End; i++ {
				got = append(got, res.Doc().WordText(i))
			}
			if last.Role != "user" || strings.Join(got, " ") != "After these words. Done." {
				t.Fatalf("last turn = %+v words %q", last, got)
			}
			if h := headingOf(t, res.Doc(), last.Heading); h.Level != 1 || h.Parent != -1 {
				t.Fatalf("last turn heading = %+v", h)
			}
			for _, b := range res.Doc().Blocks() {
				if b.Pos > last.Words.Start {
					t.Fatalf("block at %d leaked into the last turn starting at %d", b.Pos, last.Words.Start)
				}
			}
		}
	})
}

func TestSpeakerNameIsAlwaysLiteral(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		name := rapid.StringMatching(`[ -~é☃]{1,20}`).Draw(t, "name")
		body := rapid.SampledFrom([]string{"", "hello there.", "# Title\n\ntext", "- item"}).Draw(t, "body")
		in := "=== agent ===\n" + body + "\n"
		plain, err := convo.ParseWith(strings.NewReader(in), convo.Options{Names: map[string]string{"agent": name}})
		if err != nil {
			t.Fatal(err)
		}
		said, err := convo.ParseWith(strings.NewReader(in), convo.Options{Names: map[string]string{"agent": name}, Speaker: convo.SpeakerWords})
		if err != nil {
			t.Fatal(err)
		}
		speaker := strings.Join(strings.Fields(name), " ")
		if speaker == "" {
			speaker = "agent"
		}
		want := append([]string{"from:"}, strings.Fields(speaker)...)
		got := words(said, 0)
		lead := strings.Join(want, " ")
		if !strings.HasPrefix(got, lead) {
			t.Fatalf("words %q do not start with %q", got, lead)
		}
		if rest := strings.TrimSpace(strings.TrimPrefix(got, lead)); rest != words(plain, 0) {
			t.Fatalf("turn's own words changed: %q, want %q", rest, words(plain, 0))
		}
		if said.Turns()[0].Speaker != speaker {
			t.Fatalf("speaker %q, want %q", said.Turns()[0].Speaker, speaker)
		}
	})
}
