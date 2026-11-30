package converse

import (
	"bufio"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

func TestTrackerFollowsAReplyThroughRoles(t *testing.T) {
	r := func(s string) []string { return strings.Fields(s) }
	type step struct {
		sent  string // roles when a reply goes out; empty means no send
		roles string // roles to look at
		ended bool
		want  State
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{"nothing sent", []step{{roles: "u a", want: Idle}}},
		{"sent, written, answered", []step{
			{sent: "u a", roles: "u a", want: Pending},
			{roles: "u a u", want: Answering},
			{roles: "u a u a", want: Idle},
			{roles: "u a u a", want: Idle},
		}},
		{"the agent speaks before the reply is in the file", []step{
			{sent: "u a", roles: "u a a", want: Pending},
			{roles: "u a a u", want: Answering},
			{roles: "u a a u a", want: Idle},
		}},
		{"second reply before the answer", []step{
			{sent: "u a", roles: "u a u", want: Answering},
			{sent: "u a u", roles: "u a u", want: Interrupted},
			{roles: "u a u u", want: Interrupted},
			{roles: "u a u u a", want: Idle},
		}},
		{"the conversation ends while waiting", []step{
			{sent: "u", roles: "u u", ended: true, want: Interrupted},
		}},
		{"a reply after an answer is not an interruption", []step{
			{sent: "u a", roles: "u a u a", want: Idle},
			{sent: "u a u a", roles: "u a u a", want: Pending},
		}},
		{"the conversation starts over", []step{
			{sent: "u a u a", roles: "u", want: Idle},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tr Tracker
			for i, st := range tt.steps {
				if st.sent != "" {
					tr.Sent(r(st.sent))
				}
				if got := tr.State(r(st.roles), st.ended); got != st.want {
					t.Fatalf("step %d: state %q, want %q", i, got, st.want)
				}
			}
		})
	}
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
	a, err := NewLines("agent", start, timing.NewFakeClock())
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
	a, err := NewLines("agent", start, timing.NewFakeClock())
	if err != nil {
		t.Fatal(err)
	}
	agent.say.Close()
	if b, err := io.ReadAll(a.Input().Reader); err != nil || len(b) != 0 {
		t.Errorf("read %q, %v; want the stream to end empty", b, err)
	}
}

func TestLinesAdapterNeedsTheCommandToStart(t *testing.T) {
	_, err := NewLines("nope --x", func(string) (Process, error) { return nil, errors.New("not found") }, timing.NewAutoClock())
	if err == nil || !strings.Contains(err.Error(), "start nope") || strings.Contains(err.Error(), "--x") {
		t.Errorf("error %v", err)
	}
}

// stuckAgent never reads what it is sent, but goes on talking.
type stuckAgent struct {
	out  *io.PipeReader
	outW *io.PipeWriter
	inR  *io.PipeReader
	inW  *io.PipeWriter
}

func TestLinesAdapterKeepsShowingAnAgentThatDoesNotReadItsInput(t *testing.T) {
	agent := &stuckAgent{}
	agent.out, agent.outW = io.Pipe()
	agent.inR, agent.inW = io.Pipe() // nobody reads inR: a write blocks
	clk := timing.NewFakeClock()
	a, err := NewLines("agent", func(string) (Process, error) { return (*stuckProc)(agent), nil }, clk)
	if err != nil {
		t.Fatal(err)
	}
	sent := make(chan error, 1)
	go func() { sent <- a.Send("hello") }()
	clk.WaitCreated(1)

	go io.WriteString(agent.outW, "Still thinking.\n")
	rd := bufio.NewReader(a.Input().Reader)
	for _, want := range []string{"\n", "=== agent ===\n", "Still thinking.\n"} {
		if got, err := rd.ReadString('\n'); err != nil || got != want {
			t.Fatalf("got %q, %v; want %q: the agent's output stalled behind the reply", got, err, want)
		}
	}
	clk.Advance(SendTimeout)
	if err := <-sent; err == nil || !strings.Contains(err.Error(), "not reading") {
		t.Errorf("Send returned %v, want the agent is not reading", err)
	}
	if err := a.Close(); err != nil {
		t.Error(err)
	}
}

func TestLinesAdapterSendEndsWhenClosed(t *testing.T) {
	agent := &stuckAgent{}
	agent.out, agent.outW = io.Pipe()
	agent.inR, agent.inW = io.Pipe()
	clk := timing.NewFakeClock()
	a, err := NewLines("agent", func(string) (Process, error) { return (*stuckProc)(agent), nil }, clk)
	if err != nil {
		t.Fatal(err)
	}
	sent := make(chan error, 1)
	go func() { sent <- a.Send("hello") }()
	clk.WaitCreated(1)
	a.Close()
	if err := <-sent; err == nil {
		t.Error("Send succeeded on a closed conversation")
	}
}

type stuckProc stuckAgent

func (p *stuckProc) Stdout() io.Reader { return p.out }
func (p *stuckProc) Stdin() io.Writer  { return p.inW }
func (p *stuckProc) Close() error      { p.outW.Close(); return p.inW.Close() }

func TestPipedAdapterPassesTheConversationThrough(t *testing.T) {
	agent, start := newFakeAgent()
	a, err := NewPiped("agent | convert", start, timing.NewFakeClock())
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
	go io.WriteString(agent.say, "=== agent ===\nHello.\n=== footer ===\ndone\n")
	for _, want := range []string{"=== agent ===", "Hello.", "=== footer ===", "done"} {
		if got := next(); got != want {
			t.Fatalf("got %q, want %q: the converted conversation is shown as it is", got, want)
		}
	}
	sent := make(chan error, 1)
	go func() { sent <- a.Send("fix it") }()
	for _, want := range []string{"", "=== user ===", "fix it"} {
		if got := next(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if got := <-agent.got; got != "fix it" {
		t.Errorf("the command was sent %q", got)
	}
	if err := <-sent; err != nil {
		t.Error(err)
	}
	a.Close()
}

// eagerProc answers a line the moment it is read, before the write of that
// line has returned to the sender, as a program on pipes may.
type eagerProc struct {
	say *io.PipeWriter
	out *io.PipeReader
}

func (p *eagerProc) Stdout() io.Reader { return p.out }
func (p *eagerProc) Stdin() io.Writer  { return p }
func (p *eagerProc) Write(b []byte) (int, error) {
	_, err := io.WriteString(p.say, "=== agent ===\nAnswer.\n")
	return len(b), err
}
func (p *eagerProc) Close() error { return p.say.Close() }

func TestPipedAdapterShowsTheReplyBeforeTheAnswerToIt(t *testing.T) {
	proc := &eagerProc{}
	proc.out, proc.say = io.Pipe()
	a, err := NewPiped("agent | convert", func(string) (Process, error) { return proc, nil }, timing.NewFakeClock())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	go a.Send("fix it")
	rd := bufio.NewReader(a.Input().Reader)
	var got []string
	for len(got) < 4 {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		if line != "\n" {
			got = append(got, strings.TrimRight(line, "\n"))
		}
	}
	if want := []string{"=== user ===", "fix it", "=== agent ===", "Answer."}; !slices.Equal(got, want) {
		t.Errorf("conversation %q, want %q", got, want)
	}
}

func TestPipedAdapterSaysWhenTheAgentDidNotGetTheReply(t *testing.T) {
	agent := &stuckAgent{}
	agent.out, agent.outW = io.Pipe()
	agent.inR, agent.inW = io.Pipe() // nobody reads inR: a write blocks
	clk := timing.NewFakeClock()
	a, err := NewPiped("agent | convert", func(string) (Process, error) { return (*stuckProc)(agent), nil }, clk)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	lines := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(a.Input().Reader)
		for sc.Scan() {
			if sc.Text() != "" {
				lines <- sc.Text()
			}
		}
	}()
	sent := make(chan error, 1)
	go func() { sent <- a.Send("hello") }()
	clk.WaitCreated(1)
	clk.Advance(SendTimeout)
	if err := <-sent; err == nil || !strings.Contains(err.Error(), "not reading") {
		t.Fatalf("Send returned %v, want the agent is not reading", err)
	}
	var got []string
	for len(got) < 4 {
		got = append(got, <-lines)
	}
	if want := []string{"=== user ===", "hello", "=== note ===", "The agent did not get that reply."}; !slices.Equal(got, want) {
		t.Errorf("conversation %q, want %q", got, want)
	}
}
