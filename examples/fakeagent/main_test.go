package main

import (
	"bufio"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// pipeline is fakeagent piped through its adapter, as the profile in
// docs/agent.md runs them, without a shell or a process.
type pipeline struct {
	replies *io.PipeWriter
	shown   io.Reader
}

func (p *pipeline) Stdout() io.Reader { return p.shown }
func (p *pipeline) Stdin() io.Writer  { return p.replies }
func (p *pipeline) Close() error      { return p.replies.Close() }

func startPipeline(args []string) converse.Process {
	repliesR, repliesW := io.Pipe()
	nativeR, nativeW := io.Pipe()
	shownR, shownW := io.Pipe()
	go func() { agent(args, repliesR, nativeW); nativeW.Close() }()
	go func() { adapt(nativeR, shownW); shownW.Close() }()
	return &pipeline{replies: repliesW, shown: shownR}
}

func TestTheScriptedAgentThroughItsAdapterIsAConversation(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		replies []string
		want    []string
	}{
		{"a new session greets", nil, nil,
			[]string{"=== agent ===", "Hello from fakeagent."}},
		{"a resumed session says which", []string{"--resume", "s1"}, nil,
			[]string{"=== agent ===", "Resuming s1."}},
		{"a reply is answered in a new turn", nil, []string{"hello  there"},
			[]string{"=== agent ===", "Hello from fakeagent.", "=== user ===", "hello there", "=== agent ===", "You said: hello there"}},
		{"a reply of 200000 characters", nil, []string{strings.Repeat("x", 200000)},
			[]string{"=== agent ===", "Hello from fakeagent.", "=== user ===", strings.Repeat("x", 200000), "=== agent ===", "You said: " + strings.Repeat("x", 200000)}},
		{"two replies", nil, []string{"one", "two"},
			[]string{"=== agent ===", "Hello from fakeagent.", "=== user ===", "one", "=== agent ===", "You said: one", "=== user ===", "two", "=== agent ===", "You said: two"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := converse.NewPiped("fakeagent", func(string) (converse.Process, error) { return startPipeline(tt.args), nil }, timing.NewFakeClock())
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			shown := make(chan string, 64)
			go func() {
				sc := bufio.NewScanner(a.Input().Reader)
				sc.Buffer(nil, 1<<20)
				for sc.Scan() {
					if sc.Text() != "" {
						shown <- sc.Text()
					}
				}
				close(shown)
			}()
			var got []string
			next := func() {
				t.Helper()
				select {
				case line := <-shown:
					got = append(got, line)
				case <-time.After(5 * time.Second):
					t.Fatalf("the conversation stopped at %q, want %q", got, tt.want)
				}
			}
			for len(got) < 2 {
				next()
			}
			for _, reply := range tt.replies {
				if err := a.Send(reply); err != nil {
					t.Fatal(err)
				}
				for range 4 { // the user's turn, then the agent's
					next()
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("conversation\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestTheAdapterSaysWhatItDoesNotUnderstand(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"speech opens a turn that end closes", "say a\nsay b\nend\nsay c\n", "\n=== agent ===\na\nb\n\n=== agent ===\nc\n"},
		{"speech that looks like a marker is text", "say === user ===\n", "\n=== agent ===\n === user ===\n"},
		{"a line in no known form is speech", "hmm\n", "\n=== agent ===\nhmm\n"},
		{"nothing in, nothing out", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			adapt(strings.NewReader(tt.in), &out)
			if out.String() != tt.want {
				t.Errorf("got %q, want %q", out.String(), tt.want)
			}
		})
	}
}
