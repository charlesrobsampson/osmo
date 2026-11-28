package convo_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/doc/convo"
)

func parse(t *testing.T, in string, f convo.Format) *convo.Result {
	t.Helper()
	res, err := convo.Parse(strings.NewReader(in), f)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return res
}

func words(res *convo.Result, turn int) string {
	span := res.Turns()[turn].Words
	var out []string
	for i := span.Start; i < span.End; i++ {
		out = append(out, res.Doc().WordText(i))
	}
	return strings.Join(out, " ")
}

func TestPlainText(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		turns    []convo.Turn
		texts    []string
		problems []int
	}{
		{
			name:  "two turns",
			in:    "=== user ===\nWhat is Go?\n=== agent ===\nA language. It compiles.\n",
			turns: []convo.Turn{{Role: "user"}, {Role: "agent"}},
			texts: []string{"What is Go?", "A language. It compiles."},
		},
		{
			name:  "attributes",
			in:    "=== agent id=t12 decision ===\nShall I delete it?\n",
			turns: []convo.Turn{{Role: "agent", ID: "t12", NeedsDecision: true}},
			texts: []string{"Shall I delete it?"},
		},
		{
			name:  "text before the first marker is a turn",
			in:    "pasted log line\n\n=== user ===\nhi\n",
			turns: []convo.Turn{{Role: "text"}, {Role: "user"}},
			texts: []string{"pasted log line", "hi"},
		},
		{
			name:  "blank text before the first marker is not a turn",
			in:    "\n\n=== user ===\nhi\n",
			turns: []convo.Turn{{Role: "user"}},
			texts: []string{"hi"},
		},
		{
			name:  "empty turn keeps its section",
			in:    "=== user ===\n=== agent ===\nanswer\n",
			turns: []convo.Turn{{Role: "user"}, {Role: "agent"}},
			texts: []string{"", "answer"},
		},
		{
			name:  "not markers",
			in:    "=== user ===\n=== x\n  === y ===\n==== z ====\n=== ===\n",
			turns: []convo.Turn{{Role: "user"}},
			texts: []string{"=== x === y === ==== z ==== === ==="},
		},
		{
			name:     "bad attribute is reported and read as text",
			in:       "=== user ===\nhi\n=== agent nope ===\nbye\n",
			turns:    []convo.Turn{{Role: "user"}},
			texts:    []string{"hi === agent nope === bye"},
			problems: []int{3},
		},
		{
			name:     "id needs a value",
			in:       "=== agent id= ===\n",
			turns:    []convo.Turn{{Role: "text"}},
			texts:    []string{"=== agent id= ==="},
			problems: []int{1},
		},
		{
			name:  "CRLF and trailing spaces on the marker",
			in:    "=== user ===  \r\nhi\r\n=== agent ===\r\nyo\r\n",
			turns: []convo.Turn{{Role: "user"}, {Role: "agent"}},
			texts: []string{"hi", "yo"},
		},
		{
			name:  "explicit text turn with an empty body is kept",
			in:    "=== text id=9 decision ===\n\n=== agent ===\nhi",
			turns: []convo.Turn{{Role: "text", ID: "9", NeedsDecision: true}, {Role: "agent"}},
			texts: []string{"", "hi"},
		},
		{
			name:     "a two word role is reported and read as text",
			in:       "=== my agent ===\nhi\n",
			turns:    []convo.Turn{{Role: "text"}},
			texts:    []string{"=== my agent === hi"},
			problems: []int{1},
		},
		{
			name:  "empty input",
			in:    "",
			turns: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := parse(t, tt.in, convo.Text)
			checkTurns(t, res, tt.turns, tt.texts)
			var lines []int
			for _, p := range res.Problems() {
				lines = append(lines, p.Line)
			}
			if !reflect.DeepEqual(lines, tt.problems) {
				t.Errorf("problem lines = %v, want %v", lines, tt.problems)
			}
		})
	}
}

func checkTurns(t *testing.T, res *convo.Result, want []convo.Turn, texts []string) {
	t.Helper()
	if len(res.Turns()) != len(want) {
		t.Fatalf("got %d turns, want %d: %+v", len(res.Turns()), len(want), res.Turns())
	}
	if res.Doc().HeadingCount() != len(want) {
		t.Fatalf("got %d headings, want %d", res.Doc().HeadingCount(), len(want))
	}
	for i, w := range want {
		got := res.Turns()[i]
		if got.Role != w.Role || got.ID != w.ID || got.NeedsDecision != w.NeedsDecision {
			t.Errorf("turn %d = %+v, want %+v", i, got, w)
		}
		h := headingOf(t, res.Doc(), got.Heading)
		if h.Level != 1 || h.Title != w.Role || h.Parent != -1 || h.Pos != got.Words.Start {
			t.Errorf("turn %d heading = %+v, turn %+v", i, h, got)
		}
		if g := words(res, i); g != texts[i] {
			t.Errorf("turn %d words = %q, want %q", i, g, texts[i])
		}
	}
}

func TestJSONLines(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		turns    []convo.Turn
		texts    []string
		problems []int
	}{
		{
			name:  "all fields",
			in:    `{"role":"agent","text":"Delete it?","needs_decision":true,"id":"a1"}` + "\n",
			turns: []convo.Turn{{Role: "agent", ID: "a1", NeedsDecision: true}},
			texts: []string{"Delete it?"},
		},
		{
			name:  "required fields only",
			in:    `{"role":"user","text":"hi there"}`,
			turns: []convo.Turn{{Role: "user"}},
			texts: []string{"hi there"},
		},
		{
			name:  "unknown fields are ignored",
			in:    `{"role":"user","text":"hi","tokens":12,"meta":{"a":[1,2]},"id":"x"}`,
			turns: []convo.Turn{{Role: "user", ID: "x"}},
			texts: []string{"hi"},
		},
		{
			name:  "blank lines and CRLF",
			in:    "\n{\"role\":\"user\",\"text\":\"a\"}\r\n\r\n   \n{\"role\":\"agent\",\"text\":\"b\"}\r\n",
			turns: []convo.Turn{{Role: "user"}, {Role: "agent"}},
			texts: []string{"a", "b"},
		},
		{
			name:  "empty text is allowed",
			in:    `{"role":"user","text":""}`,
			turns: []convo.Turn{{Role: "user"}},
			texts: []string{""},
		},
		{
			name:  "newlines inside text make paragraphs",
			in:    `{"role":"agent","text":"one.\n\ntwo."}`,
			turns: []convo.Turn{{Role: "agent"}},
			texts: []string{"one. two."},
		},
		{
			name: "malformed lines are reported and skipped",
			in: `{"role":"user","text":"a"}` + "\n" +
				`{not json` + "\n" +
				`[1,2]` + "\n" +
				`{"role":"user"}` + "\n" +
				`{"text":"x"}` + "\n" +
				`{"role":"","text":"x"}` + "\n" +
				`{"role":1,"text":"x"}` + "\n" +
				`{"role":"a","text":"x","needs_decision":"yes"}` + "\n" +
				`null` + "\n" +
				`{"role":"agent","text":"b"}` + "\n",
			turns:    []convo.Turn{{Role: "user"}, {Role: "agent"}},
			texts:    []string{"a", "b"},
			problems: []int{2, 3, 4, 5, 6, 7, 8, 9},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := parse(t, tt.in, convo.JSONL)
			checkTurns(t, res, tt.turns, tt.texts)
			var lines []int
			for _, p := range res.Problems() {
				lines = append(lines, p.Line)
			}
			if !reflect.DeepEqual(lines, tt.problems) {
				t.Errorf("problem lines = %v, want %v", lines, tt.problems)
			}
		})
	}
}

func TestProblemsNeverCarryText(t *testing.T) {
	secret := "hunter2-secret"
	for _, in := range []string{
		`{"role":"user","text":"` + secret + `"` + "\n",
		`{"role":1,"text":"` + secret + `"}` + "\n",
		`{"text":"` + secret + `"}` + "\n",
	} {
		res := parse(t, in, convo.JSONL)
		if len(res.Problems()) != 1 {
			t.Fatalf("%q: problems = %v", in, res.Problems())
		}
		if strings.Contains(res.Problems()[0].Reason, secret) {
			t.Errorf("reason leaks text: %q", res.Problems()[0].Reason)
		}
	}
	res := parse(t, "=== agent "+secret+" ===\n", convo.Text)
	if len(res.Problems()) != 1 || strings.Contains(res.Problems()[0].Reason, secret) {
		t.Errorf("text marker problem = %v", res.Problems())
	}
}

func TestAutoDetect(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		role     string
		problems int
	}{
		{"json lines", "\n  {\"role\":\"agent\",\"text\":\"hi\"}\n", "agent", 0},
		{"marker text", "=== agent ===\nhi\n", "agent", 0},
		{"plain text", "just words\n", "text", 0},
		{"a log starting with { falls back to plain text", "{ not json } log\nmore\n", "text", 0},
		{"JSON lines with some bad lines stay JSON lines", "{bad\n{\"role\":\"user\",\"text\":\"a\"}\n", "user", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := parse(t, tt.in, convo.Auto)
			if len(res.Problems()) != tt.problems {
				t.Errorf("problems = %v, want %d", res.Problems(), tt.problems)
			}
			if tt.role == "" {
				if len(res.Turns()) != 0 {
					t.Errorf("turns = %+v, want none", res.Turns())
				}
				return
			}
			if len(res.Turns()) != 1 || res.Turns()[0].Role != tt.role {
				t.Errorf("turns = %+v, want one %q turn", res.Turns(), tt.role)
			}
		})
	}
}

func TestForcedFormat(t *testing.T) {
	jsonLine := `{"role":"agent","text":"hi"}`
	res := parse(t, jsonLine, convo.Text)
	if len(res.Turns()) != 1 || res.Turns()[0].Role != "text" || words(res, 0) != jsonLine {
		t.Errorf("forced text: %+v", res.Turns())
	}
	res = parse(t, "=== agent ===\nhi\n", convo.JSONL)
	if len(res.Turns()) != 0 || len(res.Problems()) != 2 {
		t.Errorf("forced JSON lines: turns %v problems %v", res.Turns(), res.Problems())
	}
}

func TestSameConversationInBothForms(t *testing.T) {
	text := "=== user id=u1 ===\nWhat now? Tell me.\n\nPlease.\n=== agent id=a1 decision ===\nShall I go on, Dr. Who?\n"
	lines := `{"role":"user","id":"u1","text":"What now? Tell me.\n\nPlease."}` + "\n" +
		`{"role":"agent","id":"a1","needs_decision":true,"text":"Shall I go on, Dr. Who?"}` + "\n"
	a, b := parse(t, text, convo.Text), parse(t, lines, convo.JSONL)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("results differ:\n%+v\n%+v", a, b)
	}
}

func TestDocumentMatchesTurnsParsedApart(t *testing.T) {
	texts := []string{"One. Two three.\n\nFour.", "", "Five six? Seven!"}
	var in strings.Builder
	for _, s := range texts {
		line, _ := json.Marshal(map[string]string{"role": "r", "text": s})
		in.Write(line)
		in.WriteByte('\n')
	}
	res := parse(t, in.String(), convo.JSONL)

	var wantWords, wantSentences, wantParagraphs int
	for i, s := range texts {
		d, err := doc.ParseMarkdown(strings.NewReader(s))
		if err != nil {
			t.Fatal(err)
		}
		turn := res.Turns()[i]
		if turn.Words.Start != wantWords || turn.Words.End != wantWords+d.WordCount() {
			t.Errorf("turn %d words = %+v, want start %d count %d", i, turn.Words, wantWords, d.WordCount())
		}
		for j, w := range d.Words() {
			got, _ := res.Doc().Word(wantWords + j)
			if got.Text != w.Text || got.Sentence != w.Sentence+wantSentences || got.Paragraph != w.Paragraph+wantParagraphs {
				t.Errorf("turn %d word %d = %+v, want %+v shifted", i, j, got, w)
			}
		}
		wantWords += d.WordCount()
		wantSentences += d.SentenceCount()
		wantParagraphs += d.ParagraphCount()
	}
	if res.Doc().WordCount() != wantWords || res.Doc().SentenceCount() != wantSentences || res.Doc().ParagraphCount() != wantParagraphs {
		t.Errorf("document counts = %d/%d/%d, want %d/%d/%d", res.Doc().WordCount(), res.Doc().SentenceCount(), res.Doc().ParagraphCount(), wantWords, wantSentences, wantParagraphs)
	}
	if p := headingOf(t, res.Doc(), 1).Pos; p != res.Turns()[2].Words.Start {
		t.Errorf("empty turn heading Pos = %d, want next word %d", p, res.Turns()[2].Words.Start)
	}
}

func TestVeryLongTurns(t *testing.T) {
	const n = 600_000
	body := strings.TrimSpace(strings.Repeat("word ", n))
	line, _ := json.Marshal(map[string]string{"role": "agent", "text": body})
	for name, c := range map[string]struct {
		in string
		f  convo.Format
	}{
		"json line":  {string(line) + "\n", convo.JSONL},
		"text turn":  {"=== agent ===\n" + body + "\n", convo.Text},
		"auto, json": {string(line), convo.Auto},
	} {
		t.Run(name, func(t *testing.T) {
			res := parse(t, c.in, c.f)
			if len(res.Problems()) != 0 || len(res.Turns()) != 1 || res.Doc().WordCount() != n {
				t.Errorf("problems %d turns %d words %d", len(res.Problems()), len(res.Turns()), res.Doc().WordCount())
			}
		})
	}
}

type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("disk gone") }

func TestReadErrors(t *testing.T) {
	if _, err := convo.Parse(endless{}, convo.Auto); !errors.Is(err, convo.ErrTooLarge) {
		t.Errorf("endless input: err = %v, want ErrTooLarge", err)
	}
	if _, err := convo.Parse(failing{}, convo.Auto); err == nil || !strings.Contains(err.Error(), "disk gone") {
		t.Errorf("failing reader: err = %v", err)
	}
}

func TestInvalidUTF8(t *testing.T) {
	res := parse(t, "=== user ===\nbad \xff byte\n", convo.Text)
	if got := words(res, 0); got != "bad � byte" {
		t.Errorf("words = %q", got)
	}
}
