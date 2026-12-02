package main

import (
	"bytes"
	"github.com/charlesrobsampson/osmo/internal/follow"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// Synthetic Claude Code lines.
const (
	ccAsk    = `{"type":"user","uuid":"u1","message":{"content":"<system-reminder>hidden</system-reminder>Fix the build"}}` + "\n"
	ccCall   = `{"type":"assistant","uuid":"a1","message":{"id":"m1","content":[{"type":"tool_use","name":"Bash","input":{"command":"make"}}]}}` + "\n"
	ccAnswer = `{"type":"assistant","uuid":"a2","message":{"id":"m2","content":[{"type":"text","text":"Built it."}]}}` + "\n"
)

func TestFollowReadsAClaudeCodeSessionWithoutAConverter(t *testing.T) {
	for _, args := range [][]string{{"--follow"}, {"--follow", "--format", "claude-code"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			f := newFakeEnv(nil, true)
			f.env.clock = timing.NewAutoClock()
			path := write(t, "session.jsonl", ccAsk+ccCall+ccAnswer)
			var out, errb bytes.Buffer
			if code := runWith(append(args, path), &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			v := viewOf(t, f.started)
			if !strings.Contains(v, "from:") || strings.Contains(v, "hidden") {
				t.Fatalf("the question is not shown, or the injected text is:\n%s", v)
			}
		})
	}
}

func TestAutoReadsALogAsPlainText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.log")
	appendTo(t, path, "build started\nbuild done\n")
	f := newFeedFor(t, source{kind: followFile, path: path}, config.Default(), "")
	if res := f.Result(); res.Adapter() != "" || len(res.Turns()) != 1 || res.Turns()[0].Role != "text" {
		t.Fatalf("adapter %q, turns %+v; want a plain text turn", res.Adapter(), res.Turns())
	}
}

func newFeedFor(t *testing.T, src source, cfg config.Config, format string) *follow.Feed {
	t.Helper()
	env := environment{getenv: func(string) string { return "" }, clock: timing.NewFakeClock(), format: format}
	_, f, err := openFollow(src, cfg, env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	return f
}

func TestFormatNamesAToolFromTheConfigOnly(t *testing.T) {
	cfg, err := config.Parse([]byte(`{"adapters": {"zed": {"role": "who", "text": "msg", "user": ["me"], "agent": ["bot"]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "zed.log")
	appendTo(t, path, `{"who":"me","msg":"hello there"}`+"\n"+`{"who":"bot","msg":"hi"}`+"\n")
	for _, format := range []string{"", "zed"} {
		f := newFeedFor(t, source{kind: followFile, path: path}, cfg, format)
		if res := f.Result(); res.Adapter() != "zed" || len(res.Turns()) != 2 || res.Turns()[1].Role != "agent" {
			t.Errorf("format %q: adapter %q, turns %+v", format, res.Adapter(), res.Turns())
		}
	}
	// Without the config the same file is only JSON lines of an unknown shape.
	if res := newFeedFor(t, source{kind: followFile, path: path}, config.Default(), "").Result(); res.Adapter() != "" {
		t.Errorf("adapter %q without the config, want none", res.Adapter())
	}
}

func TestFormatErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	appendTo(t, path, ccAsk)
	env := environment{getenv: func(string) string { return "" }, clock: timing.NewFakeClock(), format: "nope"}
	if _, _, err := openFollow(source{kind: followFile, path: path}, config.Default(), env); err == nil || !strings.Contains(err.Error(), "claude-code") {
		t.Errorf("error %v, want one that lists the formats", err)
	}
	if _, err := parseArgs([]string{"--format", "text", path}, new(bytes.Buffer)); err == nil || !strings.Contains(err.Error(), "--follow") {
		t.Errorf("error %v, want --format to ask for --follow", err)
	}
}

func TestFollowShowChangesWhatTheFeedBrings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	appendTo(t, path, ccAsk+ccCall+ccAnswer)
	clk := timing.NewFakeClock()
	env := environment{getenv: func(string) string { return "" }, clock: clk}
	res, f, err := openFollow(source{kind: followFile, path: path}, config.Default(), env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	if got := res.Doc().HeadingCount(); got != 2 {
		t.Fatalf("headings with text = %d, want 2", got)
	}
	f.SetShow("tools")
	msg := next(t, f, clk, 0, nil)
	if !msg.Reshaped || msg.Result.Doc().HeadingCount() != 4 {
		t.Errorf("reshaped %v, headings %d; want true and 4 with the tool call as its own turn and section", msg.Reshaped, msg.Result.Doc().HeadingCount())
	}
	f.SetShow("text")
	if msg := next(t, f, clk, 0, nil); !msg.Reshaped || msg.Result.Doc().HeadingCount() != 2 {
		t.Errorf("back to text: reshaped %v, headings %d", msg.Reshaped, msg.Result.Doc().HeadingCount())
	}
}

func TestFollowFolderSwitchesToANewerFile(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.jsonl")
	appendTo(t, old, ccAsk)
	appendTo(t, filepath.Join(dir, "notes.txt"), "not a transcript\n")
	clk := timing.NewFakeClock()
	env := environment{getenv: func(string) string { return "" }, clock: clk}
	res, f, err := openFollow(source{kind: followFolder, path: dir}, config.Default(), env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	if res.Adapter() != "claude-code" || len(res.Turns()) != 1 {
		t.Fatalf("adapter %q, %d turns; want the newest transcript read", res.Adapter(), len(res.Turns()))
	}

	msg := next(t, f, clk, 1, func() { appendTo(t, old, ccAnswer) })
	if msg.Reset || msg.Switched != "" || len(msg.Result.Turns()) != 2 {
		t.Fatalf("growth of the followed file: reset %v, switched %q, %d turns", msg.Reset, msg.Switched, len(msg.Result.Turns()))
	}

	fresh := filepath.Join(dir, "fresh.jsonl")
	msg = next(t, f, clk, 2, func() {
		appendTo(t, fresh, `{"type":"user","uuid":"n1","message":{"content":"a new session"}}`+"\n")
		if err := os.Chtimes(fresh, time.Now().Add(time.Hour), time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	})
	if !msg.Reset || msg.Switched != "fresh.jsonl" || wordsOf(msg) != "from: user a new session" {
		t.Fatalf("reset %v, switched %q, words %q", msg.Reset, msg.Switched, wordsOf(msg))
	}
	// The old file growing again does not take the reader back: only a new file switches.
	msg = next(t, f, clk, 3, func() {
		appendTo(t, old, ccAsk)
		appendTo(t, fresh, ccAnswer)
	})
	if msg.Switched != "" || msg.Reset || wordsOf(msg) != "from: user a new session from: agent Built it." {
		t.Errorf("switched %q, reset %v, words %q; want the new file read on and the old one left", msg.Switched, msg.Reset, wordsOf(msg))
	}
}

func TestFollowFolderWithNothingToFollowSaysSo(t *testing.T) {
	dir := t.TempDir()
	appendTo(t, filepath.Join(dir, "notes.txt"), "not a transcript\n")
	env := environment{getenv: func(string) string { return "" }, clock: timing.NewFakeClock()}
	_, _, err := openFollow(source{kind: followFolder, path: dir}, config.Default(), env)
	if err == nil || !strings.Contains(err.Error(), "no .jsonl transcript in") {
		t.Errorf("error %v, want it to say the folder has no transcript", err)
	}
}

func TestFollowFolderThatIsNotThere(t *testing.T) {
	_, _, err := openFollow(source{kind: followFolder, path: filepath.Join(t.TempDir(), "missing")}, config.Default(), environment{getenv: func(string) string { return "" }})
	if err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Errorf("error %v", err)
	}
}

func TestFollowFolderLeavesAFileThatIsStillBeingWritten(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.jsonl")
	appendTo(t, old, ccAsk)
	clk := timing.NewFakeClock()
	env := environment{getenv: func(string) string { return "" }, clock: clk}
	_, f, err := openFollow(source{kind: followFolder, path: dir}, config.Default(), env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)

	appendTo(t, filepath.Join(dir, "empty.jsonl"), "")
	msg := next(t, f, clk, 1, func() { appendTo(t, old, ccAnswer) })
	if msg.Switched != "" {
		t.Fatalf("switched to %q, a file with nothing in it is not a session yet", msg.Switched)
	}

	appendTo(t, filepath.Join(dir, "new.jsonl"), `{"type":"user","uuid":"n1","message":{"content":"new session"}}`+"\n")
	appendTo(t, old, ccAsk) // the old session is still going
	msg = next(t, f, clk, 2, nil)
	if msg.Switched != "" || len(msg.Result.Turns()) != 3 {
		t.Fatalf("the old file's last bytes come first: switched %q, %d turns", msg.Switched, len(msg.Result.Turns()))
	}
	appendTo(t, old, ccAnswer) // and it keeps going, which must not hold the switch back
	msg = next(t, f, clk, 3, nil)
	if msg.Switched != "new.jsonl" || wordsOf(msg) != "from: user new session" {
		t.Fatalf("switched %q, words %q; want the new session", msg.Switched, wordsOf(msg))
	}
}
