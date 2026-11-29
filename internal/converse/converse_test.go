package converse

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestTrackerFollowsAReplyByTurnCount(t *testing.T) {
	tests := []struct {
		name  string
		steps func(*Tracker) []State
		want  []State
	}{
		{"nothing sent", func(tr *Tracker) []State { return []State{tr.State(3, false)} }, []State{Idle}},
		{"sent, then written, then answered", func(tr *Tracker) []State {
			tr.Sent(3)
			return []State{tr.State(3, false), tr.State(4, false), tr.State(5, false), tr.State(5, false)}
		}, []State{Pending, Answering, Idle, Idle}},
		{"second reply before the answer", func(tr *Tracker) []State {
			tr.Sent(3)
			a := tr.State(4, false)
			tr.Sent(4)
			return []State{a, tr.State(4, false), tr.State(5, false), tr.State(6, false)}
		}, []State{Answering, Interrupted, Interrupted, Idle}},
		{"the conversation ends while waiting", func(tr *Tracker) []State {
			tr.Sent(1)
			return []State{tr.State(2, true)}
		}, []State{Interrupted}},
		{"a reply after an answer is not an interruption", func(tr *Tracker) []State {
			tr.Sent(1)
			tr.State(3, false)
			tr.Sent(3)
			return []State{tr.State(3, false)}
		}, []State{Pending}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.steps(new(Tracker))
			if strings.Join(toStrings(got), ",") != strings.Join(toStrings(tt.want), ",") {
				t.Errorf("states %q, want %q", got, tt.want)
			}
		})
	}
}

func toStrings(s []State) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = string(v)
	}
	return out
}

func TestFileAdapterGivesRepliesToTheSendCommand(t *testing.T) {
	type call struct{ command, stdin string }
	tests := []struct {
		name      string
		send      string
		runErr    error
		wantCalls []call
		wantErr   string
	}{
		{"sends on stdin", "tool reply -", nil, []call{{"tool reply -", "hello\n"}}, ""},
		{"no command", "", nil, nil, "no --send"},
		{"command fails", "tool", errors.New("exit status 1"), []call{{"tool", "hello\n"}}, "exit status 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []call
			a := NewFile("thread.md", tt.send, func(command, stdin string) error {
				calls = append(calls, call{command, stdin})
				return tt.runErr
			})
			if a.Input().Path != "thread.md" {
				t.Errorf("input %+v", a.Input())
			}
			err := a.Send("hello\n")
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("error %v, want %q", err, tt.wantErr)
			}
			if (a.Check() == nil) != (tt.send != "") {
				t.Errorf("Check %v with send %q", a.Check(), tt.send)
			}
			if len(calls) != len(tt.wantCalls) || len(calls) == 1 && calls[0] != tt.wantCalls[0] {
				t.Errorf("calls %v, want %v", calls, tt.wantCalls)
			}
		})
	}
}

// fakeAgent is a program wired with pipes: the test writes what the agent says
// and reads what it is sent.
type fakeAgent struct {
	say     *io.PipeWriter
	stdout  *io.PipeReader
	got     chan string
	stdin   *io.PipeWriter
	stopped bool
}

func newFakeAgent() (*fakeAgent, Start) {
	f := &fakeAgent{got: make(chan string, 8)}
	var inR *io.PipeReader
	f.stdout, f.say = io.Pipe()
	inR, f.stdin = io.Pipe()
	go func() {
		sc := bufio.NewScanner(inR)
		for sc.Scan() {
			f.got <- sc.Text()
		}
	}()
	return f, func(string) (Process, error) { return f, nil }
}

func (f *fakeAgent) Stdout() io.Reader { return f.stdout }
func (f *fakeAgent) Stdin() io.Writer  { return f.stdin }
func (f *fakeAgent) Close() error {
	f.stopped = true
	f.say.Close()
	return f.stdin.Close()
}

func TestLinesAdapterMakesATurnPerExchange(t *testing.T) {
	agent, start := newFakeAgent()
	a, err := NewLines("agent", start)
	if err != nil {
		t.Fatal(err)
	}
	rd := bufio.NewReader(a.Input().Reader)
	next := func() string {
		t.Helper()
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		return strings.TrimRight(line, "\n")
	}
	say := func(s string) { go io.WriteString(agent.say, s) }

	say("Hello.\nHow can I help?\n")
	for _, want := range []string{"", "=== agent ===", "Hello.", "How can I help?"} {
		if got := next(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	go func() {
		if err := a.Send("fix the\nbuild\n"); err != nil {
			t.Error(err)
		}
	}()
	if got := <-agent.got; got != "fix the build" {
		t.Errorf("the agent was sent %q, want one line", got)
	}
	for _, want := range []string{"", "=== user ===", "fix the build"} {
		if got := next(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	say("=== agent ===\n")
	for _, want := range []string{"", "=== agent ===", " === agent ==="} {
		if got := next(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if err := a.Close(); err != nil || !agent.stopped {
		t.Errorf("Close: %v, stopped %v", err, agent.stopped)
	}
}

func TestLinesAdapterEndsTheStreamWhenTheAgentEnds(t *testing.T) {
	agent, start := newFakeAgent()
	a, err := NewLines("agent", start)
	if err != nil {
		t.Fatal(err)
	}
	agent.say.Close()
	if b, err := io.ReadAll(a.Input().Reader); err != nil || len(b) != 0 {
		t.Errorf("read %q, %v; want the stream to end empty", b, err)
	}
}

func TestLinesAdapterNeedsTheCommandToStart(t *testing.T) {
	_, err := NewLines("nope --x", func(string) (Process, error) { return nil, errors.New("not found") })
	if err == nil || !strings.Contains(err.Error(), "start nope") || strings.Contains(err.Error(), "--x") {
		t.Errorf("error %v", err)
	}
}
