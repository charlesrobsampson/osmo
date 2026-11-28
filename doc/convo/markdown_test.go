package convo_test

import (
	"encoding/json"
	"iter"
	"reflect"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/doc/convo"
)

const richTurn = "Intro **bold** text.\n\n## Part one\n\n- first item\n- second item\n\n```go\nx := 1\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n![pic](p.png)\n\nClosing words.\n"

// values collects the second values of a document's indexed walk.
func values[T any](seq iter.Seq2[int, T]) []T {
	var out []T
	for _, v := range seq {
		out = append(out, v)
	}
	return out
}

// headingOf is heading i of d, failing the test when there is none.
func headingOf(t interface {
	Helper()
	Fatalf(string, ...any)
}, d *doc.Document, i int) doc.Heading {
	t.Helper()
	h, ok := d.Heading(i)
	if !ok {
		t.Fatalf("no heading %d in %d", i, d.HeadingCount())
	}
	return h
}

func markdown(t *testing.T, s string) *doc.Document {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestTurnReadsAsMarkdown(t *testing.T) {
	res := parse(t, "=== agent ===\n"+richTurn, convo.Text)
	want := markdown(t, richTurn)
	if !reflect.DeepEqual(values(res.Doc().Words()), values(want.Words())) || !reflect.DeepEqual(values(res.Doc().Sentences()), values(want.Sentences())) ||
		!reflect.DeepEqual(values(res.Doc().Paragraphs()), values(want.Paragraphs())) || !reflect.DeepEqual(values(res.Doc().Blocks()), values(want.Blocks())) {
		t.Errorf("turn differs from the same Markdown document:\n%+v\n%+v", res.Doc(), want)
	}
	kinds := []doc.BlockKind{doc.BlockCode, doc.BlockTable, doc.BlockImage}
	for i, b := range res.Doc().Blocks() {
		if b.Kind != kinds[i] {
			t.Errorf("block %d kind = %s, want %s", i, b.Kind, kinds[i])
		}
	}
}

func TestBlocksOfLaterTurnsShift(t *testing.T) {
	res := parse(t, "=== user ===\nOne two.\n=== agent ===\nThree.\n\n```\ncode\n```\n\nFour.\n", convo.Text)
	if b, _ := res.Doc().Block(0); res.Doc().BlockCount() != 1 || b.Pos != 3 {
		t.Errorf("blocks = %+v, want one at word 3", values(res.Doc().Blocks()))
	}
}

type outline struct {
	Level  int
	Title  string
	Parent int
}

func outlineOf(d *doc.Document) []outline {
	var out []outline
	for _, h := range d.Headings() {
		out = append(out, outline{h.Level, h.Title, h.Parent})
	}
	return out
}

func TestHeadingsNestUnderTheirTurn(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []outline
	}{
		{"no headings", "=== user ===\nhello\n=== agent ===\nbye\n",
			[]outline{{1, "user", -1}, {1, "agent", -1}}},
		{"h1 goes to level 2", "=== agent ===\n# Top\ntext\n",
			[]outline{{1, "agent", -1}, {2, "Top", 0}}},
		{"h6 stays at the deepest level", "=== agent ===\n###### Deep\ntext\n",
			[]outline{{1, "agent", -1}, {6, "Deep", 0}}},
		{"h5 and h6 both end at 6 and are siblings", "=== agent ===\n# A\n##### B\n###### C\n",
			[]outline{{1, "agent", -1}, {2, "A", 0}, {6, "B", 1}, {6, "C", 1}}},
		{"levels nest and pop", "=== agent ===\n# A\n## B\n### C\n## D\n# E\n",
			[]outline{{1, "agent", -1}, {2, "A", 0}, {3, "B", 1}, {4, "C", 2}, {3, "D", 1}, {2, "E", 0}}},
		{"first heading deeper than h1 hangs from the turn", "=== agent ===\n### Skipped\n",
			[]outline{{1, "agent", -1}, {4, "Skipped", 0}}},
		{"headings do not nest across turns", "=== user ===\n# A\n=== agent ===\n## B\n",
			[]outline{{1, "user", -1}, {2, "A", 0}, {1, "agent", -1}, {3, "B", 2}}},
		{"heading with emphasis", "=== agent ===\n# The *real* plan\n",
			[]outline{{1, "agent", -1}, {2, "The real plan", 0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := outlineOf(parse(t, tt.in, convo.Text).Doc()); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("headings = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHeadingPositionsAgreeWithTheDocument(t *testing.T) {
	res := parse(t, "=== user ===\nHi there.\n=== agent ===\nBefore.\n\n# Plan\n\nStep one.\n=== user ===\nThanks.\n", convo.Text)
	if len(res.Turns()) != 3 {
		t.Fatalf("turns = %d", len(res.Turns()))
	}
	for i, turn := range res.Turns() {
		if h := headingOf(t, res.Doc(), turn.Heading); h.Level != 1 || h.Pos != turn.Words.Start {
			t.Errorf("turn %d heading = %+v, words %+v", i, h, turn.Words)
		}
	}
	// "Plan" is a word of the agent turn: Before. Plan Step one.
	var inner doc.Heading
	for _, h := range res.Doc().Headings() {
		if h.Title == "Plan" {
			inner = h
		}
	}
	if w := res.Doc().WordText(inner.Pos); w != "Plan" || inner.Pos < res.Turns()[1].Words.Start || inner.Pos >= res.Turns()[1].Words.End {
		t.Errorf("Plan heading at word %d (%q), agent turn %+v", inner.Pos, w, res.Turns()[1].Words)
	}
}

func TestTurnThatIsOnlyAHeading(t *testing.T) {
	res := parse(t, "=== agent ===\n# Done\n=== user ===\nok\n", convo.Text)
	if got := words(res, 0); got != "Done" {
		t.Errorf("words = %q", got)
	}
	if headingOf(t, res.Doc(), 0).Pos != 0 || headingOf(t, res.Doc(), 1).Pos != 0 || headingOf(t, res.Doc(), 2).Pos != 1 {
		t.Errorf("heading positions = %+v", values(res.Doc().Headings()))
	}
}

func TestTurnThatIsOnlyABlock(t *testing.T) {
	res := parse(t, "=== user ===\nhi\n=== agent ===\n```\ncode\n```\n=== user ===\nbye\n", convo.Text)
	if got := res.Turns()[1].Words; got.Start != 1 || got.End != 1 {
		t.Errorf("block-only turn words = %+v", got)
	}
	if b, _ := res.Doc().Block(0); res.Doc().BlockCount() != 1 || b.Pos != 1 {
		t.Errorf("blocks = %+v", values(res.Doc().Blocks()))
	}
}

func TestMarkerInsideFenceStillStartsATurn(t *testing.T) {
	res := parse(t, "=== agent ===\n```\nunclosed\n=== user ===\nhello\n", convo.Text)
	if len(res.Turns()) != 2 || res.Turns()[1].Role != "user" || words(res, 1) != "hello" {
		t.Errorf("turns = %+v", res.Turns())
	}
}

func TestSameMarkdownConversationInBothForms(t *testing.T) {
	text := "=== user id=u1 ===\nWhat now?\n=== agent id=a1 decision ===\n" + richTurn
	var lines strings.Builder
	for _, turn := range [][3]string{{"user", "u1", "What now?\n"}, {"agent", "a1", richTurn}} {
		fields := map[string]any{"role": turn[0], "id": turn[1], "text": turn[2]}
		if turn[0] == "agent" {
			fields["needs_decision"] = true
		}
		line, _ := json.Marshal(fields)
		lines.Write(line)
		lines.WriteByte('\n')
	}
	a, b := parse(t, text, convo.Text), parse(t, lines.String(), convo.JSONL)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("results differ:\n%+v\n%+v", a, b)
	}
}

func TestFollowerReadsMarkdownLikeParse(t *testing.T) {
	in := "=== user ===\nHi.\n=== agent ===\n" + richTurn + "\n# Last\n\n```\nunclosed\n=== user ===\nThanks.\n\n```\nopen\n```\n"
	f := convo.NewFollower(convo.Text, nil)
	if err := f.Write([]byte(in)); err != nil {
		t.Fatal(err)
	}
	want := parse(t, in, convo.Text)
	if want.Doc().BlockCount() != 5 || want.Doc().HeadingCount() != 5 {
		t.Fatalf("sample has %d blocks and %d headings, want 5 and 5", want.Doc().BlockCount(), want.Doc().HeadingCount())
	}
	sameResult(t, f.Result(), want)
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	sameResult(t, f.Result(), want)
}
