package convo_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

// pipeAdapter reads "role|id|kind|text" lines: a small tool with real behavior.
// Kinds are text, think, call:<name>, result; "bad" lines are unusable and
// "other" lines are of a kind it does not read.
func pipeAdapter() convo.Adapter {
	return convo.Adapter{
		Name:   "pipe",
		Detect: func(l string) bool { return strings.Count(l, "|") >= 3 },
		Record: func(line []byte) (convo.Record, error) {
			f := strings.SplitN(string(line), "|", 4)
			if len(f) != 4 {
				return convo.Record{}, errors.New("quotes " + string(line))
			}
			rec := convo.Record{Role: f[0], ID: f[1]}
			switch {
			case f[2] == "other":
				return rec, convo.ErrSkip
			case f[2] == "think":
				rec.Parts = []convo.Part{{Kind: convo.PartThinking, Text: f[3]}}
			case f[2] == "result":
				rec.Parts = []convo.Part{{Kind: convo.PartToolResult, Text: f[3]}}
			case strings.HasPrefix(f[2], "call:"):
				rec.Parts = []convo.Part{{Kind: convo.PartToolCall, Name: strings.TrimPrefix(f[2], "call:"), Text: f[3]}}
			default:
				rec.Parts = []convo.Part{{Text: f[3]}}
			}
			return rec, nil
		},
	}
}

const pipeSession = `user|u1|text|Please list the files.
agent|m1|think|Thinking about it.
agent|m1|text|Listing them now.
agent|m1|call:Bash|ls -la
|u2|result|# inner heading
other|x|other|ignored
agent|m2|text|Two files.
`

// outline is the headings as "level title", indented by level.
func headingOutline(r *convo.Result) []string {
	var out []string
	for _, h := range r.Doc().Headings() {
		out = append(out, strings.Repeat("  ", h.Level-1)+h.Title)
	}
	return out
}

func TestAdapterPartsNestUnderTheirTurn(t *testing.T) {
	tests := []struct {
		name string
		show convo.Show
		want []string
	}{
		{"text only", convo.ShowText, []string{"user", "agent", "agent"}},
		{"tools", convo.ShowTools, []string{"user", "agent", "  tool: Bash", "  result", "    inner heading", "agent"}},
		{"all", convo.ShowAll, []string{"user", "agent", "  thinking", "  tool: Bash", "  result", "    inner heading", "agent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := convo.ParseWith(strings.NewReader(pipeSession), convo.Options{Adapters: []convo.Adapter{pipeAdapter()}, Show: tt.show})
			if err != nil {
				t.Fatal(err)
			}
			if got := headingOutline(res); strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("outline = %q, want %q", got, tt.want)
			}
			if res.Adapter() != "pipe" || res.Skipped() != 1 {
				t.Errorf("adapter %q, skipped %d; want pipe, 1", res.Adapter(), res.Skipped())
			}
		})
	}
}

func TestAdapterTurnSpansCoverTheirParts(t *testing.T) {
	res, _ := convo.ParseWith(strings.NewReader(pipeSession), convo.Options{Adapters: []convo.Adapter{pipeAdapter()}, Show: convo.ShowAll})
	turns := res.Turns()
	if len(turns) != 3 || turns[1].ID != "m1" {
		t.Fatalf("turns = %+v", turns)
	}
	var words []string
	for p := turns[1].Words.Start; p < turns[1].Words.End; p++ {
		w, _ := res.Doc().Word(p)
		words = append(words, w.Text)
	}
	if got, want := strings.Join(words, " "), "Listing them now. Thinking about it. ls -la inner heading"; got != want {
		t.Errorf("words of the agent turn = %q, want %q", got, want)
	}
}

func TestAdapterBadLineIsAProblemWithoutItsText(t *testing.T) {
	in := "user|u1|text|hello\nsecret words without bars\nuser|u2|text|again\n"
	res, err := convo.ParseWith(strings.NewReader(in), convo.Options{Adapters: []convo.Adapter{pipeAdapter()}, Adapter: "pipe"})
	if err != nil {
		t.Fatal(err)
	}
	ps := res.Problems()
	if len(ps) != 1 || ps[0].Line != 2 || strings.Contains(ps[0].Reason, "secret") {
		t.Errorf("problems = %+v, want one for line 2 without the text", ps)
	}
	if res.TurnCount() != 2 {
		t.Errorf("turns = %d, want the lines around the bad one kept", res.TurnCount())
	}
}

func TestAdapterIsChosenByAutoOnlyWhenItRecognizesTheInput(t *testing.T) {
	tests := []struct {
		name, in, adapter string
		turns             int
	}{
		{"its own input", "user|u1|text|hi\n", "pipe", 1},
		{"a log", "plain log line\nanother line\n", "", 1},
		{"conversation json lines", `{"role":"user","text":"hi"}` + "\n", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, _ := convo.ParseWith(strings.NewReader(tt.in), convo.Options{Adapters: []convo.Adapter{pipeAdapter()}})
			if res.Adapter() != tt.adapter || res.TurnCount() != tt.turns {
				t.Errorf("adapter %q with %d turns, want %q with %d", res.Adapter(), res.TurnCount(), tt.adapter, tt.turns)
			}
		})
	}
}

func TestAdapterNamedThatIsNotGivenIsAnError(t *testing.T) {
	_, err := convo.ParseWith(strings.NewReader("x"), convo.Options{Adapter: "nope"})
	if !errors.Is(err, convo.ErrUnknownAdapter) {
		t.Errorf("err = %v, want ErrUnknownAdapter", err)
	}
}

func TestFollowerShowChangesWhatIsReadWithoutReadingAgain(t *testing.T) {
	fl, _ := convo.NewFollowerWith(convo.Options{Adapters: []convo.Adapter{pipeAdapter()}})
	if err := fl.Write([]byte(pipeSession)); err != nil {
		t.Fatal(err)
	}
	if got := len(headingOutline(fl.Result())); got != 3 {
		t.Fatalf("headings with text = %d, want 3", got)
	}
	fl.SetShow(convo.ShowAll)
	if got := len(headingOutline(fl.Result())); got != 7 {
		t.Errorf("headings with all = %d, want 7", got)
	}
	fl.SetShow(convo.ShowText)
	if got := len(headingOutline(fl.Result())); got != 3 {
		t.Errorf("headings back with text = %d, want 3", got)
	}
}
