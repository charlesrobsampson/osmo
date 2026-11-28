package main

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func TestFollowSaysWhoSpoke(t *testing.T) {
	const talk = "=== user ===\nhello\n=== agent ===\nhi\n=== commodore name=Ada ===\nsalute\n"
	tests := []struct {
		name  string
		file  string
		words string
		who   []string
	}{
		{"default reads from: first", `{"follow": {"names": {"user": "charley", "agent": "claude"}}}`,
			"from: charley hello from: claude hi from: Ada salute", []string{"charley", "claude", "Ada"}},
		{"label leaves the words alone", `{"follow": {"speaker": "label", "names": {"user": "charley"}}}`,
			"hello hi salute", []string{"charley", "agent", "Ada"}},
		{"off", `{"follow": {"speaker": "off"}}`, "hello hi salute", []string{"user", "agent", "Ada"}},
		{"no config names: the role as written", `{}`, "from: user hello from: agent hi from: Ada salute", []string{"user", "agent", "Ada"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.Parse([]byte(tt.file))
			if err != nil {
				t.Fatal(err)
			}
			env := environment{getenv: func(string) string { return "" }, stdin: strings.NewReader(talk), clock: timing.NewAutoClock()}
			_, f, err := openFollow(source{kind: followStdin}, cfg, env)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			msg := f.Next()
			for !msg.Ended {
				msg = f.Next()
			}
			if got := wordsOf(msg); got != tt.words {
				t.Errorf("words %q, want %q", got, tt.words)
			}
			var who []string
			for _, turn := range msg.Result.Turns() {
				who = append(who, turn.Speaker)
			}
			if strings.Join(who, ",") != strings.Join(tt.who, ",") {
				t.Errorf("speakers %v, want %v", who, tt.who)
			}
		})
	}
}

func TestFollowNamesClaudeCodeAgent(t *testing.T) {
	session := ccAsk + `{"type":"assistant","uuid":"a2","message":{"id":"m2","model":"claude-opus-x","content":[{"type":"text","text":"Built it."}]}}` + "\n"
	env := environment{getenv: func(string) string { return "" }, stdin: strings.NewReader(session), clock: timing.NewAutoClock()}
	_, f, err := openFollow(source{kind: followStdin}, config.Default(), env)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	msg := f.Next()
	for !msg.Ended {
		msg = f.Next()
	}
	if got := wordsOf(msg); got != "from: user Fix the build from: claude Built it." {
		t.Fatalf("words %q", got)
	}
}
