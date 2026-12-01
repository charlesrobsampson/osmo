package convo_test

import (
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

func turnTimes(res *convo.Result) []string {
	var got []string
	for _, tn := range res.Turns() {
		if tn.Time.IsZero() {
			got = append(got, "-")
			continue
		}
		got = append(got, tn.Time.UTC().Format("01-02T15:04:05"))
	}
	return got
}

func TestTurnTimeFromTheSource(t *testing.T) {
	tests := []struct {
		name  string
		input string
		opts  convo.Options
		want  string
	}{
		{"claude code fixture: first record's time, bad one is none",
			readTestdata(t, "claudecode_times.jsonl"), convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}},
			"11-30T23:58:10 11-30T23:58:12 12-01T09:05:00 -"},
		{"json lines timestamp",
			`{"role":"user","text":"a","timestamp":"2026-12-01T10:00:00Z"}` + "\n" + `{"role":"agent","text":"b"}` + "\n" + `{"role":"user","text":"c","timestamp":"2026-12-01T10:30:00+02:00"}` + "\n",
			convo.Options{}, "12-01T10:00:00 - 12-01T08:30:00"},
		{"thread file with time attribute",
			"=== user time=2026-12-01T10:00:00Z ===\nhi\n=== agent date=2026-12-01T10:01:00Z ===\nhello\n=== user time=yesterday ===\nbye\n",
			convo.Options{}, "12-01T10:00:00 12-01T10:01:00 -"},
		{"thread file without times",
			"=== user ===\nhi\n=== agent ===\nhello\n", convo.Options{}, "- -"},
		{"plain text", "just text\n", convo.Options{}, "-"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := convo.ParseWith(strings.NewReader(tt.input), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(turnTimes(res), " "); got != tt.want {
				t.Errorf("times = %s, want %s", got, tt.want)
			}
			if len(res.Problems()) != 0 {
				t.Errorf("problems = %v, want none", res.Problems())
			}
		})
	}
}

func TestFollowerStampsTurnsReceivedLive(t *testing.T) {
	tests := []struct {
		name  string
		first string
		later []string
		opts  convo.Options
		want  string
	}{
		{"json lines", `{"role":"user","text":"a"}` + "\n", []string{`{"role":"agent","text":"b"}` + "\n", `{"role":"user","text":"c","timestamp":"2026-12-01T10:00:00Z"}` + "\n"},
			convo.Options{}, "- 12-01T12:00:00 12-01T10:00:00"},
		{"thread file, open turn keeps its stamp", "=== user ===\na\n", []string{"=== agent ===\nb\n", "more\n"},
			convo.Options{}, "- 12-01T12:00:00"},
		{"adapter records", `{"type":"user","uuid":"u1","sessionId":"s","message":{"role":"user","content":"a"}}` + "\n",
			[]string{`{"type":"assistant","uuid":"a1","sessionId":"s","message":{"id":"m","role":"assistant","content":[{"type":"text","text":"b"}]}}` + "\n", `{"type":"assistant","uuid":"a2","sessionId":"s","message":{"id":"m","role":"assistant","content":[{"type":"text","text":"c"}]}}` + "\n"},
			convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}}, "- 12-01T12:00:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
			f, err := convo.NewFollowerWith(tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.Write([]byte(tt.first)); err != nil {
				t.Fatal(err)
			}
			f.Receive(func() time.Time { return now })
			for _, chunk := range tt.later {
				if err := f.Write([]byte(chunk)); err != nil {
					t.Fatal(err)
				}
				now = now.Add(time.Hour) // a stamp must not move when the turn is read again
			}
			if got := strings.Join(turnTimes(f.Result()), " "); got != tt.want {
				t.Errorf("times = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParseNeverStampsReceivedTime(t *testing.T) {
	res, err := convo.ParseWith(strings.NewReader("=== user ===\nhi\n"), convo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Turns()[0].Time.IsZero() {
		t.Errorf("a file read whole has no received time, got %v", res.Turns()[0].Time)
	}
}
