package converse

import (
	"io"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

func TestPreloadTranscript(t *testing.T) {
	transcript := strings.Join([]string{
		`{"type":"file-history-snapshot","messageId":"m0","snapshot":{}}`,
		`{"type":"user","uuid":"u1","sessionId":"s","message":{"role":"user","content":"Why is the cache big?"}}`,
		`{"type":"assistant","uuid":"a1","sessionId":"s","message":{"id":"m1","model":"claude-x","content":[{"type":"text","text":"It holds build output."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"du -sh cache"}}]}}`,
		`{"type":"user","uuid":"u2","sessionId":"s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"2G cache"}]}}`,
		`{"type":"assistant","uuid":"a2","sessionId":"s","message":{"id":"m2","model":"claude-x","content":[{"type":"text","text":"=== user ==="}]}}`,
		`not json`,
	}, "\n") + "\n"
	got, err := PreloadTranscript(strings.NewReader(transcript), convo.ClaudeCode())
	if err != nil {
		t.Fatal(err)
	}
	want := "=== user ===\nWhy is the cache big?\n\n=== agent ===\nIt holds build output.\n\n=== tool ===\n`Bash` ` du -sh cache `\n\n=== agent ===\n === user ===\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPreloadTranscriptEmpty(t *testing.T) {
	if got, err := PreloadTranscript(strings.NewReader(""), convo.ClaudeCode()); err != nil || got != "" {
		t.Errorf("got %q, %v; want nothing", got, err)
	}
}

// repeating is an endless reader of one line.
type repeating struct{ line string }

func (r repeating) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		n += copy(p[n:], r.line[n%len(r.line):])
	}
	return len(p), nil
}

func TestPreloadTranscriptRefusesOneThatIsTooLong(t *testing.T) {
	line := `{"type":"user","uuid":"u","sessionId":"s","message":{"role":"user","content":"x"}}` + "\n"
	_, err := PreloadTranscript(io.LimitReader(repeating{line}, maxPreload+10), convo.ClaudeCode())
	if err == nil || !strings.Contains(err.Error(), "64 MiB") {
		t.Errorf("error %v; want it to say the transcript is too long, not show part of it", err)
	}
}
