package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

const thread = "=== charles id=c1 ===\nIs the cache safe to remove?\n\n=== claude id=k1 ===\nIt holds two gigabytes of build output.\n"

// driver is the part of the runtime a conversation needs: it runs the commands
// the model asks for in the background and feeds the messages back.
type driver struct {
	t    *testing.T
	m    tea.Model
	msgs chan tea.Msg
}

func (d *driver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if b, ok := msg.(tea.BatchMsg); ok {
			for _, c := range b {
				d.run(c)
			}
			return
		}
		d.msgs <- msg
	}()
}

func (d *driver) update(msg tea.Msg) {
	var cmd tea.Cmd
	d.m, cmd = d.m.Update(msg)
	d.run(cmd)
}

func (d *driver) press(k string) { d.update(tea.KeyPressMsg{Code: []rune(k)[0], Text: k}) }

func (d *driver) screen() string { return d.m.View().Content }

// until feeds messages to the model until the screen satisfies want.
func (d *driver) until(what string, want func(string) bool) string {
	d.t.Helper()
	deadline := time.After(5 * time.Second)
	for !want(d.screen()) {
		select {
		case msg := <-d.msgs:
			d.update(msg)
		case <-deadline:
			d.t.Fatalf("never saw %s; the screen is:\n%s", what, d.screen())
		}
	}
	return d.screen()
}

func has(s string) func(string) bool { return func(v string) bool { return strings.Contains(v, s) } }

// converseRun runs osmo converse with fake editor, send command and agent, and
// hands the model to script while the feed is still open.
type converseRun struct {
	t       *testing.T
	file    string
	typed   string // what the person writes in the editor
	cancel  bool
	sent    []string // what the send command got on its standard input
	command []string // the send commands that ran
	sendErr error
	onSend  func(text string) // what the other side does with a reply
}

// run starts osmo converse with args and calls script with the model while the
// feed is open. It returns what the program printed and its exit code.
func (c *converseRun) run(args []string, script func(d *driver)) (stderr string, code int) {
	c.t.Helper()
	f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": c.t.TempDir()}, true)
	f.env.clock = timing.NewAutoClock()
	f.env.edit = func(req edit.Request) tea.Cmd {
		return func() tea.Msg {
			return edittea.DoneMsg{Result: edit.Result{Text: c.typed, Cancelled: c.cancel}}
		}
	}
	f.env.run = func(command, stdin string) error {
		c.command = append(c.command, command)
		c.sent = append(c.sent, stdin)
		if c.sendErr == nil && c.onSend != nil {
			c.onSend(stdin)
		}
		return c.sendErr
	}
	f.env.start = func(m tea.Model, _ io.Reader) error {
		d := &driver{t: c.t, m: m, msgs: make(chan tea.Msg, 64)}
		d.update(tea.WindowSizeMsg{Width: 70, Height: 14})
		d.run(m.Init())
		script(d)
		return nil
	}
	var out, errb bytes.Buffer
	code = runWith(append([]string{"converse"}, args...), &out, &errb, f.env)
	return errb.String(), code
}

func TestConverseSendsAChangedReplyAndNothingElse(t *testing.T) {
	tests := []struct {
		name      string
		typed     string
		cancel    bool
		wantSent  []string
		wantState string
	}{
		{"changed draft", "Yes, remove it.\n", false, []string{"Yes, remove it.\n"}, "reply pending"},
		{"cancelled", "Yes, remove it.\n", true, nil, ""},
		{"empty draft", " \n\n", false, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &converseRun{t: t, file: write(t, "thread.md", thread), typed: tt.typed, cancel: tt.cancel}
			stderr, code := c.run([]string{"--file", c.file, "--send", "jybe thread reply demo --as charles -"}, func(d *driver) {
				d.press("a")
				if tt.wantState == "" {
					d.until("the reply cancelled", has("reply cancelled"))
					return
				}
				d.until("the reply sent", has("reply sent"))
				d.press("x")
				d.until("the pending state", has(tt.wantState))
			})
			if code != 0 {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
			if strings.Join(c.sent, "|") != strings.Join(tt.wantSent, "|") {
				t.Errorf("the send command got %q, want %q", c.sent, tt.wantSent)
			}
			if len(tt.wantSent) > 0 && c.command[0] != "jybe thread reply demo --as charles -" {
				t.Errorf("ran %q", c.command)
			}
			if got, _ := os.ReadFile(c.file); string(got) != thread {
				t.Errorf("osmo wrote to the conversation file:\n%s", got)
			}
		})
	}
}

func TestConverseFollowsAFileThatGrowsTurnByTurn(t *testing.T) {
	c := &converseRun{t: t, file: write(t, "thread.md", thread), typed: "Yes, remove it.\n"}
	// The other side is a thread tool: it numbers the turn and writes it, then the
	// agent answers.
	c.onSend = func(text string) {
		appendTo(t, c.file, "\n=== charles id=c2 ===\n"+text)
	}
	stderr, code := c.run([]string{"--file", c.file, "--send", "reply -"}, func(d *driver) {
		d.press("a")
		d.until("the reply sent", has("reply sent"))
		d.press("x")
		d.until("the reply in the conversation", has("reply answering"))
		appendTo(t, c.file, "\n=== claude id=k2 ===\nRemoved.\n")
		d.until("the answer", func(v string) bool {
			return strings.Contains(v, "new turns") && !strings.Contains(v, "reply answering")
		})
	})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestConverseShowsASendThatFailed(t *testing.T) {
	c := &converseRun{t: t, file: write(t, "thread.md", thread), typed: "hello", sendErr: errors.New("exit status 1")}
	stderr, code := c.run([]string{"--file", c.file, "--send", "reply -"}, func(d *driver) {
		d.press("a")
		d.until("the failure", has("reply not sent: send reply: exit status 1"))
		d.press("x")
		if strings.Contains(d.screen(), "reply pending") {
			t.Errorf("a reply that was not sent is pending:\n%s", d.screen())
		}
	})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestConverseWithoutSendCannotReply(t *testing.T) {
	c := &converseRun{t: t, file: write(t, "thread.md", thread), typed: "hello"}
	stderr, code := c.run([]string{"--file", c.file}, func(d *driver) {
		d.press("a")
		d.until("the reason", has("no --send command"))
	})
	if code != 0 || len(c.sent) != 0 {
		t.Fatalf("code %d, stderr %q, sent %q", code, stderr, c.sent)
	}
}

func TestConverseSpeedPicksTheStartingModeAndTheModeKeysSwitchLive(t *testing.T) {
	// The mode keys step through pivot, ticker, scroll and page: r goes on and R
	// goes back, so the note after a key says which mode the reader was in.
	tests := []struct {
		name string
		args []string
		key  string
		want string
	}{
		{"page without --speed: next is pivot", nil, "r", "mode: pivot"},
		{"page without --speed: back is scroll", nil, "R", "mode: scroll"},
		{"--speed starts in pivot: next is ticker", []string{"--speed"}, "r", "mode: ticker"},
		{"--speed starts in pivot: back is page", []string{"--speed"}, "R", "mode: page"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &converseRun{t: t, file: write(t, "thread.md", thread)}
			stderr, code := c.run(append([]string{"--file", c.file}, tt.args...), func(d *driver) {
				d.press(tt.key)
				d.until(tt.want, has(tt.want))
			})
			if code != 0 {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
		})
	}
}

func TestConversePlayerWaitsAtTheEndOfAGrowingFileAndGoesOn(t *testing.T) {
	c := &converseRun{t: t, file: write(t, "thread.md", "=== claude id=k1 ===\nHi.\n")}
	stderr, code := c.run([]string{"--file", c.file, "--speed"}, func(d *driver) {
		d.press(" ")
		d.until("the last word played", has("Hi."))
		appendTo(t, c.file, "\n=== claude id=k2 ===\nRemoved.\n")
		d.until("the new words played", has("Removed."))
	})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestConverseFlagsAreChecked(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"nothing to follow", nil, "--file or --lines or a command"},
		{"both", []string{"--file", "a", "--lines", "b"}, "--file or --lines or a command"},
		{"send with lines", []string{"--lines", "b", "--send", "c"}, "--send goes with --file"},
		{"extra argument", []string{"--file", "a", "b"}, "flags only"},
		{"command and file", []string{"--file", "a", "--", "claude"}, "--file or --lines or a command"},
		{"command and lines", []string{"--lines", "a", "--", "claude"}, "--file or --lines or a command"},
		{"resume without a command", []string{"--lines", "b", "--resume", "f"}, "--resume goes with a command"},
		{"resume file is missing", []string{"--resume", "/no/such/conversation", "--", "claude"}, "/no/such/conversation"},
		{"resume file is not a conversation", []string{"--resume", "NOTACONVERSATION", "--", "claude"}, "not a turn"},
		{"missing file", []string{"--file", "/no/such/file"}, "/no/such/file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &converseRun{t: t}
			args := tt.args
			for i, a := range args {
				if a == "NOTACONVERSATION" {
					args[i] = filepath.Join(t.TempDir(), "bad.jsonl")
					os.WriteFile(args[i], []byte("{\"role\":1}\n"), 0o600)
				}
			}
			stderr, code := c.run(args, func(*driver) { t.Error("the reader started") })
			if code == 0 || !strings.Contains(stderr, tt.want) {
				t.Errorf("code %d, stderr %q, want %q", code, stderr, tt.want)
			}
		})
	}
}

func TestConverseLinesTalksToAProgram(t *testing.T) {
	c := &converseRun{t: t, typed: "fix the build\n"}
	agent, start := newPipeAgent()
	f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": t.TempDir()}, true)
	f.env.clock = timing.NewAutoClock()
	f.env.agent = start
	f.env.edit = func(edit.Request) tea.Cmd {
		return func() tea.Msg { return edittea.DoneMsg{Result: edit.Result{Text: c.typed}} }
	}
	f.env.start = func(m tea.Model, _ io.Reader) error {
		d := &driver{t: t, m: m, msgs: make(chan tea.Msg, 64)}
		d.update(tea.WindowSizeMsg{Width: 70, Height: 14})
		d.run(m.Init())
		go agent.say("Hello, what shall we do?\n")
		d.until("the agent's line", has("Hello"))
		d.press("a")
		d.until("the reply sent", has("reply sent"))
		if got := <-agent.got; got != "fix the build" {
			t.Errorf("the agent was sent %q", got)
		}
		d.press("x")
		d.until("the reply in the conversation", has("reply answering"))
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{"converse", "--lines", "agent --chat"}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
}

// pipeAgent is a program wired with pipes for the lines adapter.
type pipeAgent struct {
	out *io.PipeWriter
	got chan string
	in  *io.PipeWriter
	rd  *io.PipeReader
}

func newPipeAgent() (*pipeAgent, func(string) (converse.Process, error)) {
	a := &pipeAgent{got: make(chan string, 8)}
	var outR *io.PipeReader
	outR, a.out = io.Pipe()
	a.rd, a.in = io.Pipe()
	go func() {
		sc := bufio.NewScanner(a.rd)
		for sc.Scan() {
			a.got <- sc.Text()
		}
	}()
	return a, func(string) (converse.Process, error) { return &pipeProc{a, outR}, nil }
}

func (a *pipeAgent) say(s string) { io.WriteString(a.out, s) }

type pipeProc struct {
	a *pipeAgent
	r io.Reader
}

func (p *pipeProc) Stdout() io.Reader { return p.r }
func (p *pipeProc) Stdin() io.Writer  { return p.a.in }
func (p *pipeProc) Close() error      { p.a.out.Close(); return p.a.in.Close() }

func TestStoppingConverseEndsAnAgentThatIgnoresInterrupt(t *testing.T) {
	proc, err := environment{}.startAgent()("trap '' INT; exec sleep 30")
	if err != nil {
		t.Fatal(err)
	}
	p := proc.(*agentProcess)
	p.grace = 50 * time.Millisecond
	done := make(chan struct{})
	go func() { proc.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close never returned for an agent that ignores interrupt")
	}
	if p.cmd.ProcessState == nil {
		t.Error("the agent was not waited for")
	}
}

// streamRun runs osmo converse -- with a scripted stream-json child.
type streamRun struct {
	t       *testing.T
	typed   string
	config  string // contents of the config file, if any
	command string // what the agent was started with
	real    bool   // start the command for real instead of the scripted child
	state   string // the state directory, for the log
	env     map[string]string
	sub     string       // the subcommand; converse when empty
	home    string       // the home directory of the run, when it has one
	cwd     string       // the current folder of the run
	request edit.Request // what the editor was asked to open
}

func (r *streamRun) run(args []string, script func(d *driver, agent *pipeAgent)) (stderr string, code int) {
	r.t.Helper()
	xdg := r.t.TempDir()
	if r.config != "" {
		os.MkdirAll(filepath.Join(xdg, "osmo"), 0o700)
		os.WriteFile(filepath.Join(xdg, "osmo", "config.json"), []byte(r.config), 0o600)
	}
	f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": xdg}, true)
	f.env.clock = timing.NewAutoClock()
	f.env.sendClock = timing.NewFakeClock()
	agent, start := newPipeAgent()
	if !r.real {
		f.env.agent = func(command string) (converse.Process, error) {
			r.command = command
			return start(command)
		}
	}
	if r.state != "" {
		f.env.store = &state.Store{Dir: r.state}
	}
	if r.home != "" {
		f.env.home = func() (string, error) { return r.home, nil }
		f.env.getwd = func() (string, error) { return r.cwd, nil }
	}
	for k, v := range r.env {
		f.env.getenv = envWith(f.env.getenv, k, v)
	}
	f.env.edit = func(req edit.Request) tea.Cmd {
		r.request = req
		return func() tea.Msg { return edittea.DoneMsg{Result: edit.Result{Text: r.typed}} }
	}
	f.env.start = func(m tea.Model, _ io.Reader) error {
		d := &driver{t: r.t, m: m, msgs: make(chan tea.Msg, 64)}
		d.update(tea.WindowSizeMsg{Width: 70, Height: 14})
		d.run(m.Init())
		script(d, agent)
		return nil
	}
	var out, errb bytes.Buffer
	if r.sub == "" {
		r.sub = "converse"
	}
	code = runWith(append([]string{r.sub}, args...), &out, &errb, f.env)
	return errb.String(), code
}

func TestConverseCommandRunsTheChildAndAnswersItsPermission(t *testing.T) {
	r := &streamRun{t: t, typed: "y\n"}
	stderr, code := r.run([]string{"--", "claude", "-p", "--model", "it's x"}, func(d *driver, agent *pipeAgent) {
		go agent.say(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"May I list the files?\n"}}}` + "\n" +
			`{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","tool_name":"Bash","tool_use_id":"tu1","input":{"command":"ls"}}}` + "\n")
		d.until("the permission turn", has("1 new turn"))
		d.press("a")
		d.until("the reply sent", has("reply sent"))
		var got struct {
			Type     string
			Response struct {
				RequestID string `json:"request_id"`
				Response  struct{ Behavior string }
			}
		}
		if err := json.Unmarshal([]byte(<-agent.got), &got); err != nil {
			t.Fatal(err)
		}
		if got.Type != "control_response" || got.Response.RequestID != "r1" || got.Response.Response.Behavior != "allow" {
			t.Errorf("the child was sent %+v", got)
		}
	})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if want := `exec 'claude' '-p' '--model' 'it'\''s x'`; r.command != want {
		t.Errorf("started %q, want %q", r.command, want)
	}
}

func TestConverseCommandShowsThinkingWhenTheConfigSaysAll(t *testing.T) {
	for _, tt := range []struct {
		show string
		want bool
	}{{"text", false}, {"all", true}} {
		t.Run(tt.show, func(t *testing.T) {
			r := &streamRun{t: t, config: `{"follow":{"show":"` + tt.show + `"}}`}
			_, code := r.run([]string{"--", "claude"}, func(d *driver, agent *pipeAgent) {
				go agent.say(`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"pondering"},{"type":"text","text":"Done thinking.\n"}]}}` + "\n")
				first := "Done"
				if tt.want {
					first = "pondering"
				}
				screen := d.until("the first turn", has(first))
				if got := strings.Contains(screen, "pondering"); got != tt.want {
					t.Errorf("thinking shown: %v\n%s", got, screen)
				}
			})
			if code != 0 {
				t.Fatalf("code %d", code)
			}
		})
	}
}

func TestConverseResumeShowsAnEarlierConversationFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "earlier.jsonl")
	os.WriteFile(path, []byte(`{"role":"user","text":"Remember the cache question."}`+"\n"), 0o600)
	r := &streamRun{t: t}
	_, code := r.run([]string{"--resume", path, "--", "claude"}, func(d *driver, agent *pipeAgent) {
		go agent.say(`{"type":"assistant","message":{"content":[{"type":"text","text":"Welcome back.\n"}]}}` + "\n")
		d.until("the earlier turn first and the new one after it", func(v string) bool {
			return strings.Contains(v, "Remember") && strings.Contains(v, "1 new turn")
		})
	})
	if code != 0 {
		t.Fatalf("code %d", code)
	}
}

func TestConverseCommandEndedChildIsSaid(t *testing.T) {
	r := &streamRun{t: t, typed: "hello\n"}
	_, code := r.run([]string{"--", "claude"}, func(d *driver, agent *pipeAgent) {
		agent.out.Close()
		d.until("the end", has("ended"))
		d.press("a")
		d.until("the reason", has("cannot reply here"))
	})
	if code != 0 {
		t.Fatalf("code %d", code)
	}
}

func envWith(base func(string) string, key, val string) func(string) string {
	return func(k string) string {
		if k == key {
			return val
		}
		return base(k)
	}
}

func TestConverseCommandThatCannotRunSaysWhy(t *testing.T) {
	tests := []struct {
		name string
		cmd  []string
		want string
	}{
		{"exits at once", []string{"sh", "-c", "echo broken >&2; exit 3"}, "exit status 3: broken"},
		{"exits with no output", []string{"sh", "-c", "exit 3"}, "exit status 3"},
		{"says something that is not json and exits", []string{"sh", "-c", "echo oops; exit 2"}, "oops"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &streamRun{t: t, real: true}
			stderr, code := r.run(append([]string{"--"}, tt.cmd...), func(d *driver, _ *pipeAgent) {
				d.until("the reason", has(tt.want))
				d.until("the end of the stream", has("ended")) // the reason is kept before the stream ends
			})
			if code != 0 {
				t.Fatalf("code %d", code)
			}
			if !strings.Contains(stderr, "the agent ended: exit status") {
				t.Errorf("stderr %q: the reason is not said when the reader closes", stderr)
			}
		})
	}
}

func TestConverseStatusRowSaysPendingWhileAReplyIsQueued(t *testing.T) {
	r := &streamRun{t: t, typed: "go on\n"}
	_, code := r.run([]string{"--", "claude"}, func(d *driver, agent *pipeAgent) {
		d.press("a")
		d.until("the first reply sent", has("reply sent"))
		<-agent.got
		d.press("x") // dismiss the note
		d.press("a")
		d.until("the second reply queued", has("reply pending"))
		if s := d.screen(); strings.Contains(s, "interrupted") {
			t.Errorf("a queued reply is shown as an interruption:\n%s", s)
		}
	})
	if code != 0 {
		t.Fatalf("code %d", code)
	}
}

func TestConverseLogCountsEventsAndHoldsNoText(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "osmo")
	r := &streamRun{t: t, typed: "tell me about the secret plan\n", state: dir, env: map[string]string{"OSMO_LOG": "debug"}}
	_, code := r.run([]string{"--", "claude"}, func(d *driver, agent *pipeAgent) {
		go agent.say(`{"type":"assistant","message":{"content":[{"type":"text","text":"The hidden answer.\n"}]}}` + "\n")
		d.until("the answer", has("hidden"))
		d.press("a")
		d.until("the reply", has("reply sent"))
	})
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	log, err := os.ReadFile(filepath.Join(dir, "osmo.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "kind=assistant count=1") || strings.Contains(string(log), "hidden") || strings.Contains(string(log), "secret") {
		t.Errorf("log:\n%s", log)
	}
}

func TestConverseCommandThatDoesNotExistIsRefusedBeforeTheReaderOpens(t *testing.T) {
	for _, cmd := range []string{"/nonexistent/cmd", "no-such-agent-for-osmo"} {
		r := &streamRun{t: t, real: true}
		stderr, code := r.run([]string{"--", cmd}, func(*driver, *pipeAgent) { t.Error("the reader started") })
		if code != 1 || !strings.Contains(stderr, cmd+": not found") {
			t.Errorf("%s: code %d, stderr %q", cmd, code, stderr)
		}
	}
}

func TestConverseKeepsTodaysKeysSoCtrlDDoesNotEndIt(t *testing.T) {
	c := &converseRun{t: t, file: write(t, "thread.md", thread)}
	stderr, code := c.run([]string{"--file", c.file}, func(d *driver) {
		d.update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
		for {
			select {
			case msg := <-d.msgs:
				if _, quit := msg.(tea.QuitMsg); quit {
					t.Fatal("ctrl+d ended osmo converse")
				}
				d.update(msg)
			case <-time.After(150 * time.Millisecond):
				return
			}
		}
	})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}
