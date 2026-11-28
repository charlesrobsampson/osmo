package convo_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

func parseWith(t *testing.T, in string, o convo.Options) *convo.Result {
	t.Helper()
	res, err := convo.ParseWith(strings.NewReader(in), o)
	if err != nil {
		t.Fatalf("ParseWith: %v", err)
	}
	return res
}

func TestSpeakerNames(t *testing.T) {
	names := map[string]string{"user": "charley", "agent": "claude"}
	tests := []struct {
		name  string
		in    string
		names map[string]string
		mode  convo.Speaker
		want  []string // speaker per turn
		words []string // words read per turn
	}{
		{"role maps through the config", "=== user ===\nhello there\n=== agent ===\nhi\n", names, convo.SpeakerWords,
			[]string{"charley", "claude"}, []string{"from: charley hello there", "from: claude hi"}},
		{"name in a marker beats the config", "=== agent name=hal ===\nhi\n", names, convo.SpeakerWords,
			[]string{"hal"}, []string{"from: hal hi"}},
		{"name in JSON beats the config", `{"role":"agent","name":"Ada Lovelace","text":"hi"}`, names, convo.SpeakerWords,
			[]string{"Ada Lovelace"}, []string{"from: Ada Lovelace hi"}},
		{"other roles are shown as written", "=== commodore ===\nhi\n=== Charles ===\nyo\n", names, convo.SpeakerWords,
			[]string{"commodore", "Charles"}, []string{"from: commodore hi", "from: Charles yo"}},
		{"no names at all", "=== user ===\nhi\n", nil, convo.SpeakerWords,
			[]string{"user"}, []string{"from: user hi"}},
		{"label adds no words", "=== user ===\nhello there\n", names, convo.SpeakerLabel,
			[]string{"charley"}, []string{"hello there"}},
		{"off adds no words", "=== user ===\nhello there\n", names, convo.SpeakerOff,
			[]string{"charley"}, []string{"hello there"}},
		{"a name is not Markdown", "=== agent name=*a*_b#1 ===\nhi\n", nil, convo.SpeakerWords,
			[]string{"*a*_b#1"}, []string{"from: *a*_b#1 hi"}},
		{"an empty turn still says who", "=== agent ===\n", names, convo.SpeakerWords,
			[]string{"claude"}, []string{"from: claude"}},
		{"a blank configured name falls back to the role", "=== user ===\nhi\n", map[string]string{"user": "  "}, convo.SpeakerWords,
			[]string{"user"}, []string{"from: user hi"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := parseWith(t, tt.in, convo.Options{Speaker: tt.mode, Names: tt.names})
			if len(res.Turns()) != len(tt.want) {
				t.Fatalf("got %d turns, want %d", len(res.Turns()), len(tt.want))
			}
			total := 0
			for i, turn := range res.Turns() {
				if turn.Speaker != tt.want[i] {
					t.Errorf("turn %d speaker = %q, want %q", i, turn.Speaker, tt.want[i])
				}
				if got := words(res, i); got != tt.words[i] {
					t.Errorf("turn %d words = %q, want %q", i, got, tt.words[i])
				}
				if h, _ := res.Doc().Heading(turn.Heading); h.Pos != turn.Words.Start {
					t.Errorf("turn %d heading is at word %d, turn starts at %d", i, h.Pos, turn.Words.Start)
				}
				total += turn.Words.End - turn.Words.Start
			}
			if total != res.Doc().WordCount() {
				t.Errorf("turns span %d words, document has %d", total, res.Doc().WordCount())
			}
		})
	}
}

func TestSpeakerHeadingStaysTheRole(t *testing.T) {
	res := parseWith(t, "=== user ===\nhi\n", convo.Options{Speaker: convo.SpeakerWords, Names: map[string]string{"user": "charley"}})
	if h, _ := res.Doc().Heading(0); h.Title != "user" {
		t.Errorf("heading = %q, want user", h.Title)
	}
}

func TestSpeakerSameInBothForms(t *testing.T) {
	o := convo.Options{Speaker: convo.SpeakerWords, Names: map[string]string{"user": "charley"}}
	text := parseWith(t, "=== user ===\nCan you help?\n=== agent name=claude id=a1 ===\nYes.\n", o)
	jsonl := parseWith(t, `{"role":"user","text":"Can you help?"}`+"\n"+`{"role":"agent","name":"claude","id":"a1","text":"Yes."}`+"\n", o)
	if !reflect.DeepEqual(text.Doc(), jsonl.Doc()) || !reflect.DeepEqual(text.Turns(), jsonl.Turns()) {
		t.Fatalf("forms differ:\n%+v\n%+v", text.Turns(), jsonl.Turns())
	}
}

func TestSpeakerFollowAppends(t *testing.T) {
	in := "=== user ===\nhello\n=== agent name=claude ===\nfirst line\nsecond line\n=== user ===\nthanks\n"
	o := convo.Options{Speaker: convo.SpeakerWords, Names: map[string]string{"user": "charley"}}
	for _, size := range []int{1, 7, 0} {
		f, err := convo.NewFollowerWith(o)
		if err != nil {
			t.Fatal(err)
		}
		feed(t, f, in, size)
		sameResult(t, f.Result(), parseWith(t, in, o))
	}
	f, _ := convo.NewFollowerWith(o)
	if err := f.Write([]byte("=== user ===\nhello\n")); err != nil {
		t.Fatal(err)
	}
	before := f.Result()
	if err := f.Write([]byte("=== agent ===\nok\n")); err != nil {
		t.Fatal(err)
	}
	after := f.Result()
	if got := words(after, 1); got != "from: agent ok" {
		t.Errorf("appended turn words = %q", got)
	}
	if words(before, 0) != words(after, 0) || before.Turns()[0].Words != after.Turns()[0].Words {
		t.Errorf("words already read moved")
	}
}

func TestSpeakerBadName(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		format convo.Format
		line   int
	}{
		{"marker name needs a value", "=== agent name= ===\nhi\n", convo.Text, 1},
		{"JSON name must be text", `{"role":"agent","name":3,"text":"hi"}`, convo.JSONL, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := parseWith(t, tt.in, convo.Options{Format: tt.format})
			if p := res.Problems(); len(p) != 1 || p[0].Line != tt.line {
				t.Fatalf("problems = %+v, want one at line %d", p, tt.line)
			}
		})
	}
}

func TestSpeakerNameGivenTwiceLastWins(t *testing.T) {
	res := parseWith(t, "=== agent name=a name=b ===\nhi\n", convo.Options{})
	if got := res.Turns()[0].Speaker; got != "b" || len(res.Problems()) != 0 {
		t.Fatalf("speaker %q, problems %v; want b and none", got, res.Problems())
	}
}
