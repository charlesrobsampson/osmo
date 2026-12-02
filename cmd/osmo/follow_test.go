package main

import (
	"bytes"
	"github.com/charlesrobsampson/osmo/internal/follow"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

const convoText = "=== user ===\nFix the build\n=== agent ===\nShall I commit it?\n"

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func wordsOf(msg tui.FollowMsg) string {
	var w []string
	for _, x := range msg.Result.Doc().Words() {
		w = append(w, x.Text)
	}
	return strings.Join(w, " ")
}

// next runs f.Next while the test advances the clock one poll at a time, and
// returns the change, or fails when none comes.
func next(t *testing.T, f *follow.Feed, clk *timing.FakeClock, timers int, before func()) tui.FollowMsg {
	t.Helper()
	ch := make(chan tui.FollowMsg, 1)
	go func() { ch <- f.Next() }()
	if before != nil {
		clk.WaitCreated(timers)
		before()
		clk.Advance(follow.Poll)
	}
	select {
	case msg := <-ch:
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("no change")
		return tui.FollowMsg{}
	}
}

func newFileFeed(t *testing.T, initial string) (*follow.Feed, *timing.FakeClock, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "run.log")
	appendTo(t, path, initial)
	clk := timing.NewFakeClock()
	env := environment{getenv: func(string) string { return "" }, clock: clk}
	res, f, err := openFollow(source{kind: followFile, path: path}, config.Default(), env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	if got := len(res.Turns()); got != strings.Count(initial, "===")/2 {
		t.Fatalf("opened with %d turns", got)
	}
	return f, clk, path
}

func TestFollowedFileGrows(t *testing.T) {
	f, clk, path := newFileFeed(t, convoText)
	msg := next(t, f, clk, 1, func() { appendTo(t, path, "=== user ===\nyes please\n") })
	if msg.Reset || msg.Ended || msg.Err != nil || len(msg.Result.Turns()) != 3 || !strings.HasSuffix(wordsOf(msg), "yes please") {
		t.Fatalf("got %+v: %s", msg, wordsOf(msg))
	}
	// Half a line is not shown until its newline arrives.
	msg = next(t, f, clk, 2, func() { appendTo(t, path, "=== agent ===\nall do") })
	if strings.HasSuffix(wordsOf(msg), "all do") && !strings.HasSuffix(wordsOf(msg), "yes please") {
		t.Fatalf("a half line showed: %s", wordsOf(msg))
	}
	msg = next(t, f, clk, 3, func() { appendTo(t, path, "ne\n") })
	if !strings.HasSuffix(wordsOf(msg), "all done") {
		t.Fatalf("got %s", wordsOf(msg))
	}
}

func TestFollowedFileCutShort(t *testing.T) {
	f, clk, path := newFileFeed(t, convoText)
	msg := next(t, f, clk, 1, func() {
		if err := os.WriteFile(path, []byte("=== agent ===\nfresh start\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if !msg.Reset || wordsOf(msg) != "from: agent fresh start" || len(msg.Result.Turns()) != 1 {
		t.Fatalf("reset %v, words %q", msg.Reset, wordsOf(msg))
	}
	msg = next(t, f, clk, 2, func() { appendTo(t, path, "more words\n") })
	if msg.Reset || wordsOf(msg) != "from: agent fresh start more words" {
		t.Fatalf("reset %v, words %q after growth", msg.Reset, wordsOf(msg))
	}
}

func TestFollowedFileRotated(t *testing.T) {
	f, clk, path := newFileFeed(t, convoText)
	msg := next(t, f, clk, 1, func() {
		// A line lands in the old file just before it is moved away.
		appendTo(t, path, "=== user ===\nlast words\n")
		if err := os.Rename(path, path+".1"); err != nil {
			t.Fatal(err)
		}
		appendTo(t, path, "=== agent ===\nnew file\n")
	})
	if msg.Reset || !strings.HasSuffix(wordsOf(msg), "last words") {
		t.Fatalf("the old file's last lines were lost: reset %v, %q", msg.Reset, wordsOf(msg))
	}
	msg = next(t, f, clk, 1, nil)
	if !msg.Reset || wordsOf(msg) != "from: agent new file" {
		t.Fatalf("reset %v, words %q", msg.Reset, wordsOf(msg))
	}
	msg = next(t, f, clk, 2, func() { appendTo(t, path, "and more\n") })
	if msg.Reset || wordsOf(msg) != "from: agent new file and more" {
		t.Fatalf("reset %v, words %q after growth", msg.Reset, wordsOf(msg))
	}
}

func TestFollowedFileGoneForAMoment(t *testing.T) {
	f, clk, path := newFileFeed(t, convoText)
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	msg := next(t, f, clk, 1, func() { appendTo(t, path, "=== agent ===\nback again\n") })
	if wordsOf(msg) != "from: agent back again" || !msg.Reset || msg.Err != nil {
		t.Fatalf("reset %v err %v words %q", msg.Reset, msg.Err, wordsOf(msg))
	}
}

func TestFollowedPipe(t *testing.T) {
	pr, pw := io.Pipe()
	env := environment{getenv: func(string) string { return "" }, stdin: pr, clock: timing.NewAutoClock()}
	res, f, err := openFollow(source{kind: followStdin}, config.Default(), env)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if len(res.Turns()) != 0 {
		t.Fatal("a pipe starts empty")
	}
	go pw.Write([]byte("=== agent ===\nhello wor"))
	msg := f.Next()
	if msg.Ended || strings.Contains(wordsOf(msg), "wor") {
		t.Fatalf("a half line showed: %q", wordsOf(msg))
	}
	go func() {
		pw.Write([]byte("ld\n"))
		pw.Close()
	}()
	var last tui.FollowMsg
	for !last.Ended {
		last = f.Next()
		if last.Err != nil {
			t.Fatal(last.Err)
		}
	}
	if wordsOf(last) != "from: agent hello world" {
		t.Fatalf("got %q", wordsOf(last))
	}
}

func TestFollowedPipeEndsWithTheLastLine(t *testing.T) {
	env := environment{getenv: func(string) string { return "" }, stdin: strings.NewReader("=== agent ===\nno newline"), clock: timing.NewAutoClock()}
	_, f, err := openFollow(source{kind: followStdin}, config.Default(), env)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var last tui.FollowMsg
	for !last.Ended {
		last = f.Next()
	}
	if wordsOf(last) != "from: agent no newline" {
		t.Fatalf("got %q", wordsOf(last))
	}
}

func TestFollowAfterCloseEnds(t *testing.T) {
	pr, _ := io.Pipe()
	env := environment{getenv: func(string) string { return "" }, stdin: pr, clock: timing.NewAutoClock()}
	_, f, _ := openFollow(source{kind: followStdin}, config.Default(), env)
	f.Close()
	if msg := f.Next(); !msg.Ended {
		t.Fatalf("got %+v", msg)
	}
}

func TestFollowSelectsItsInput(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name    string
		opts    options
		stdin   bool
		want    source
		wantErr string
	}{
		{"file", options{follow: true, path: "log.txt"}, false, source{kind: followFile, path: "log.txt"}, ""},
		{"stdin", options{follow: true}, true, source{kind: followStdin}, ""},
		{"dash", options{follow: true, path: "-"}, true, source{kind: followStdin}, ""},
		{"nothing", options{follow: true}, false, source{}, "needs a file to follow"},
		{"folder", options{follow: true, path: dir}, false, source{kind: followFolder, path: dir}, ""},
		{"resume", options{follow: true, resume: true}, false, source{}, "cannot be combined"},
		{"library", options{follow: true, library: true}, false, source{}, "cannot be combined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectInput(tt.opts, tt.stdin)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestFollowRunsTheReaderOnAConversation(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.clock = timing.NewAutoClock()
	path := write(t, "run.log", convoText)
	var out, errb bytes.Buffer
	if code := runWith([]string{"--follow", path}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	v := viewOf(t, f.started)
	if !strings.Contains(v, "from:") || !strings.Contains(v, "user") {
		t.Fatalf("the first turn is not shown:\n%s", v)
	}
	if f.started.Init() == nil {
		t.Fatal("Init asks the feed for nothing")
	}
}

func TestFollowRefusals(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no such file", []string{"--follow", filepath.Join(t.TempDir(), "missing")}, "cannot read"},
		{"image", []string{"--follow", "x.png"}, "unsupported file type"},
		{"nothing to follow", []string{"--follow"}, "needs a file to follow"},
		{"folder without transcripts", []string{"--follow", t.TempDir()}, "no .jsonl transcript in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, true)
			var out, errb bytes.Buffer
			if code := runWith(tt.args, &out, &errb, f.env); code == 0 || !strings.Contains(errb.String(), tt.want) {
				t.Fatalf("code %d, stderr %q, want %q", code, errb.String(), tt.want)
			}
			if f.runs != 0 {
				t.Fatal("the reader started")
			}
		})
	}
}
