package convo_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

// feed writes in in chunks of size bytes (all at once when size is 0), then closes.
func feed(t interface {
	Helper()
	Fatal(...any)
}, f *convo.Follower, in string, size int) {
	t.Helper()
	if size == 0 {
		size = len(in) + 1
	}
	for len(in) > 0 {
		n := min(size, len(in))
		if err := f.Write([]byte(in[:n])); err != nil {
			t.Fatal(err)
		}
		in = in[n:]
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func sameResult(t interface {
	Helper()
	Fatalf(string, ...any)
}, got, want *convo.Result) {
	t.Helper()
	if !reflect.DeepEqual(got.Doc(), want.Doc()) || !reflect.DeepEqual(got.Turns(), want.Turns()) || !reflect.DeepEqual(got.Problems(), want.Problems()) {
		t.Fatalf("follower and Parse differ:\n got %+v %+v %+v\nwant %+v %+v %+v",
			got.Doc(), got.Turns(), got.Problems(), want.Doc(), want.Turns(), want.Problems())
	}
}

func TestFollowerMatchesParse(t *testing.T) {
	inputs := map[string]string{
		"marked":         "=== user ===\nCan you remove it?\n\n=== agent id=a1 decision ===\nIt holds 2 GB. Shall I delete it?\n=== tool ===\nok",
		"implicit":       "log line one\nlog line two\n=== agent ===\nthen words\n",
		"bad marker":     "=== agent ===\nhi\n=== agent oops ===\nmore\n=== user ===\nx\n",
		"jsonl":          "{\"role\":\"user\",\"text\":\"hi there\"}\n\n{\"role\":3}\n{\"role\":\"agent\",\"needs_decision\":false,\"text\":\"ok. done\"}\n",
		"json then text": "{ not json\nplain words here\n",
		"crlf":           "=== user ===\r\nfirst\r\nsecond\r\n=== agent ===\r\nthird\r",
		"utf8":           "=== user ===\nnaïve café — ok\xff\n",
		"empty":          "",
		"only blanks":    "\n\n",
	}
	for name, in := range inputs {
		for _, size := range []int{0, 1, 2, 3, 7} {
			t.Run(name, func(t *testing.T) {
				f := convo.NewFollower(convo.Auto, nil)
				feed(t, f, in, size)
				sameResult(t, f.Result(), parse(t, in, convo.Auto))
			})
		}
	}
}

func TestFollowerShowsOnlyCompleteLines(t *testing.T) {
	tests := []struct {
		name   string
		writes []string
		want   string // words of the last turn after the last write, before Close
	}{
		{"mid word", []string{"=== agent ===\nhello wor"}, ""},
		{"line ends", []string{"=== agent ===\nhello wor", "ld\n"}, "hello world"},
		{"two lines", []string{"=== agent ===\none\ntw", "o\nthr"}, "one two"},
		{"cr then lf", []string{"=== agent ===\nabc\r", "\ndef\n"}, "abc def"},
		{"split rune", []string{"=== agent ===\ncaf\xc3", "\xa9 ok\n"}, "café ok"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := convo.NewFollower(convo.Auto, nil)
			for _, w := range tt.writes {
				if err := f.Write([]byte(w)); err != nil {
					t.Fatal(err)
				}
			}
			res := f.Result()
			got := ""
			if len(res.Turns()) > 0 {
				got = words(res, len(res.Turns())-1)
			}
			if got != tt.want {
				t.Fatalf("words %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFollowerCloseShowsLastLine(t *testing.T) {
	f := convo.NewFollower(convo.Auto, nil)
	feed(t, f, "=== agent ===\nno newline at the end", 5)
	if got := words(f.Result(), 0); got != "no newline at the end" {
		t.Fatalf("got %q", got)
	}
}

func TestFollowerKeepsEarlierPositions(t *testing.T) {
	f := convo.NewFollower(convo.Auto, nil)
	steps := []string{"=== user ===\nfirst turn here\n", "=== agent ===\nsecond", " turn\nstill second\n", "=== user ===\nthird\n"}
	var prev *convo.Result
	for _, s := range steps {
		if err := f.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
		res := f.Result()
		if prev != nil {
			for i, w := range prev.Doc().Words() {
				if res.Doc().WordText(i) != w.Text {
					t.Fatalf("word %d changed from %q to %q", i, w.Text, res.Doc().WordText(i))
				}
			}
		}
		prev = res
	}
	if len(prev.Turns()) != 3 {
		t.Fatalf("turns %d, want 3", len(prev.Turns()))
	}
}

func TestFollowerSnapshotsDoNotChange(t *testing.T) {
	f := convo.NewFollower(convo.Auto, nil)
	_ = f.Write([]byte("=== a ===\none two\n"))
	old := f.Result()
	n := old.Doc().WordCount()
	_ = f.Write([]byte("three four\n=== b ===\nfive\n"))
	if old.Doc().WordCount() != n || len(old.Turns()) != 1 {
		t.Fatalf("an earlier Result changed: %d words, %d turns", old.Doc().WordCount(), len(old.Turns()))
	}
}

func TestFollowerReset(t *testing.T) {
	f := convo.NewFollower(convo.Auto, nil)
	feed(t, f, "=== a ===\nold text\n", 0)
	f.Reset()
	feed(t, f, "{\"role\":\"b\",\"text\":\"new text\"}\n", 0)
	res := f.Result()
	if len(res.Turns()) != 1 || res.Turns()[0].Role != "b" || words(res, 0) != "new text" {
		t.Fatalf("after Reset: %+v", res.Turns())
	}
}

func TestFollowerGuess(t *testing.T) {
	patterns := []*regexp.Regexp{regexp.MustCompile(`(?i)shall i`), regexp.MustCompile(`\?\s*$`)}
	tests := []struct {
		name string
		in   string
		want []bool // Guess per turn
		dec  []bool // NeedsDecision per turn
	}{
		{"agent matches", "=== agent ===\nShall I go on?\n", []bool{true}, []bool{false}},
		{"no match", "=== agent ===\nAll done.\n", []bool{false}, []bool{false}},
		{"user never", "=== user ===\nShall I ask?\n", []bool{false}, []bool{false}},
		{"explicit wins", "=== agent decision ===\nShall I go on?\n", []bool{false}, []bool{true}},
		{"json false wins", `{"role":"agent","needs_decision":false,"text":"Shall I?"}` + "\n", []bool{false}, []bool{false}},
		{"json true", `{"role":"agent","needs_decision":true,"text":"fine."}` + "\n", []bool{false}, []bool{true}},
		{"json absent", `{"role":"agent","text":"Shall I?"}` + "\n", []bool{true}, []bool{false}},
		{"pattern sees whole turn", "=== agent ===\nline one\nShall\nI go?\n", []bool{true}, []bool{false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := convo.NewFollower(convo.Auto, patterns)
			feed(t, f, tt.in, 4)
			res := f.Result()
			for i, turn := range res.Turns() {
				if turn.Guess != tt.want[i] || turn.NeedsDecision != tt.dec[i] {
					t.Fatalf("turn %d: guess %v decision %v, want %v %v", i, turn.Guess, turn.NeedsDecision, tt.want[i], tt.dec[i])
				}
			}
		})
	}
}

func TestFollowerTooLarge(t *testing.T) {
	f := convo.NewFollower(convo.Text, nil)
	chunk := []byte(strings.Repeat("word ", 1<<20) + "\n")
	var err error
	for i := 0; i < 20 && err == nil; i++ {
		err = f.Write(chunk)
	}
	if err == nil {
		t.Fatal("no error past MaxInput")
	}
}
