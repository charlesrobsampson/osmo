package converse

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

// shown collects the conversation text the adapter makes, so a test can wait
// for what the reader would be given.
type shown struct {
	mu     sync.Mutex
	text   strings.Builder
	change chan struct{}
}

func collect(r io.Reader) *shown {
	s := &shown{change: make(chan struct{}, 1)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			s.mu.Lock()
			s.text.Write(buf[:n])
			s.mu.Unlock()
			select {
			case s.change <- struct{}{}:
			default:
			}
			if err != nil {
				return
			}
		}
	}()
	return s
}

func (s *shown) now() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}

func (s *shown) waitFor(t *testing.T, want string) string {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if got := s.now(); strings.Contains(got, want) {
			return got
		}
		select {
		case <-s.change:
		case <-deadline:
			t.Fatalf("waiting for %q, the conversation is:\n%s", want, s.now())
		}
	}
}

// claude is a scripted stream-json child.
type claude struct {
	*fakeAgent
	adapter Adapter
	seen    *shown
	t       *testing.T
}

func newClaude(t *testing.T, opts StreamOptions) *claude {
	t.Helper()
	agent, start := newFakeAgent()
	a, err := NewStreamJSON("claude -p", start, timing.NewFakeClock(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return &claude{fakeAgent: agent, adapter: a, seen: collect(a.Input().Reader), t: t}
}

func (c *claude) emit(lines ...string) {
	for _, l := range lines {
		io.WriteString(c.say, l+"\n")
	}
}

// received waits for the next line the child is sent, decoded.
func (c *claude) received() map[string]any {
	c.t.Helper()
	select {
	case line := <-c.got:
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			c.t.Fatalf("the child was sent %q: %v", line, err)
		}
		return m
	case <-time.After(5 * time.Second):
		c.t.Fatal("the child was sent nothing")
	}
	return nil
}

func (c *claude) nothingSent() {
	c.t.Helper()
	select {
	case line := <-c.got:
		c.t.Fatalf("the child was sent %q", line)
	case <-time.After(50 * time.Millisecond):
	}
}

func delta(text string) string {
	b, _ := json.Marshal(text)
	return `{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":` + string(b) + `}}}`
}

func thinkingDelta(text string) string {
	b, _ := json.Marshal(text)
	return `{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":` + string(b) + `}}}`
}

const messageStart = `{"type":"stream_event","event":{"type":"message_start","message":{"id":"m1"}}}`

func assistant(blocks string) string {
	return `{"type":"assistant","message":{"id":"m1","role":"assistant","content":[` + blocks + `]}}`
}

func result(extra string) string {
	return `{"type":"result","subtype":"success","is_error":false,"duration_ms":1234,"total_cost_usd":0.0123,"stop_reason":"end_turn","permission_denials":[]` + extra + `}`
}

func canUse(id, tool, input string) string {
	return `{"type":"control_request","request_id":"` + id + `","request":{"subtype":"can_use_tool","tool_name":"` + tool + `","input":` + input + `,"tool_use_id":"tu_` + id + `"}}`
}

func userContent(m map[string]any) string {
	msg := m["message"].(map[string]any)
	return msg["content"].(string)
}

func response(t *testing.T, m map[string]any) (id string, body map[string]any) {
	t.Helper()
	if m["type"] != "control_response" {
		t.Fatalf("sent %v, want a control_response", m)
	}
	r := m["response"].(map[string]any)
	return r["request_id"].(string), r["response"].(map[string]any)
}

func TestStreamJSONStreamsTextIntoTheOpenAgentTurn(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(`{"type":"system","subtype":"init","session_id":"s"}`, messageStart, delta("Hello, "), delta("there.\nSecond line"), delta(" done.\n"),
		assistant(`{"type":"text","text":"Hello, there.\nSecond line done.\n"}`), result(""))
	got := c.seen.waitFor(t, "end_turn")
	want := "\n=== agent ===\nHello, there.\nSecond line done.\n\n=== footer ===\nend_turn · 1.2s · $0.0123\n"
	if got != want {
		t.Errorf("conversation:\n%q\nwant\n%q", got, want)
	}
}

func TestStreamJSONShowsTheFullMessageWithoutPartialMessages(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(assistant(`{"type":"text","text":"All at once."}`), result(""))
	if got := c.seen.waitFor(t, "end_turn"); !strings.Contains(got, "=== agent ===\nAll at once.\n") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestStreamJSONShowsAToolAsOneLineWithItsInputAndResultUnderIt(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(assistant(`{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"echo  hi\n","description":"say hi"}}`),
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"hi\n=== agent ===\n","is_error":false}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":[{"type":"text","text":"boom"}],"is_error":true}]}}`)
	got := c.seen.waitFor(t, "boom\n```\n")
	for _, want := range []string{
		"\n=== tool ===\n`Bash` echo hi\n",
		"```json\n{\n  \"command\": \"echo  hi\\n\",",
		"\n# result\n```\nhi\n === agent ===\n```\n",
		"\n# result (error)\n```\nboom\n```\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "=== tool ==="); n != 1 {
		t.Errorf("%d tool turns, want the call and its results in one", n)
	}
}

func TestStreamJSONFencesAreLongerThanBackticksInTheInput(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(assistant(`{"type":"tool_use","id":"tu1","name":"Write","input":{"content":"` + "```x```" + `"}}`))
	got := c.seen.waitFor(t, "x")
	if !strings.Contains(got, "````json\n") {
		t.Errorf("the fence is too short:\n%s", got)
	}
}

func TestStreamJSONHidesThinkingUntilToggled(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(messageStart, thinkingDelta("secret plan\n"), delta("Answer.\n"), result(""))
	got := c.seen.waitFor(t, "end_turn")
	if strings.Contains(got, "secret") || strings.Contains(got, "thinking") {
		t.Errorf("thinking is shown:\n%s", got)
	}
	c.adapter.(ThinkingToggle).ShowThinking(true)
	c.emit(messageStart, thinkingDelta("second plan\n"), delta("Again.\n"))
	got = c.seen.waitFor(t, "Again.")
	if !strings.Contains(got, "=== thinking ===\nsecond plan\n") || strings.Contains(got, "secret") {
		t.Errorf("after the toggle:\n%s", got)
	}
}

func TestStreamJSONShowsThinkingWhenAsked(t *testing.T) {
	c := newClaude(t, StreamOptions{Thinking: true})
	c.emit(assistant(`{"type":"thinking","thinking":"hmm"},{"type":"text","text":"ok"}`))
	got := c.seen.waitFor(t, "ok")
	if !strings.Contains(got, "=== thinking ===\nhmm\n") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestStreamJSONPermissionIsAnsweredWithTheReply(t *testing.T) {
	tests := []struct {
		name, reply, behavior, message string
	}{
		{"allow", "y", "allow", ""},
		{"allow spelled out", "Yes, go ahead", "allow", ""},
		{"deny", "n", "deny", "n"},
		{"deny with a reason", "no, use rm -i", "deny", "no, use rm -i"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newClaude(t, StreamOptions{})
			c.emit(canUse("r1", "Bash", `{"command":"rm -rf cache"}`))
			got := c.seen.waitFor(t, "Allow?")
			if !strings.Contains(got, "=== permission ===\n`Bash` rm -rf cache\n") {
				t.Errorf("the request:\n%s", got)
			}
			if err := c.adapter.Send(tt.reply); err != nil {
				t.Fatal(err)
			}
			id, body := response(t, c.received())
			if id != "r1" || body["behavior"] != tt.behavior {
				t.Errorf("answered %q %v", id, body)
			}
			if tt.behavior == "allow" {
				in, _ := body["updatedInput"].(map[string]any)
				if in["command"] != "rm -rf cache" {
					t.Errorf("updatedInput %v, want the tool's input back", body["updatedInput"])
				}
			} else if body["message"] != tt.message {
				t.Errorf("message %v, want %q", body["message"], tt.message)
			}
			c.seen.waitFor(t, "=== user ===\n"+tt.reply)
			denials := ""
			if tt.behavior == "deny" {
				denials = `,"permission_denials":[{"tool_name":"Bash","tool_use_id":"tu_r1","tool_input":{"command":"rm -rf cache"}}]`
			}
			c.emit(result(denials))
			if got := c.seen.waitFor(t, "end_turn"); strings.Contains(got, "=== denied ===") {
				t.Errorf("a denial the person gave is shown as denied:\n%s", got)
			}
		})
	}
}

func TestStreamJSONRepliesAreNotAnAnswerUnlessTheyAreYesOrNo(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(canUse("r1", "Bash", `{"command":"ls"}`))
	c.seen.waitFor(t, "Allow?")
	if err := c.adapter.Send("maybe later"); err == nil || !strings.Contains(err.Error(), "y or n") {
		t.Errorf("error %v", err)
	}
	c.nothingSent()
	if err := c.adapter.Send("y"); err != nil {
		t.Errorf("the request was lost: %v", err)
	}
	c.received()
}

func TestStreamJSONQuestionTakesTheAnswerText(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(canUse("q1", "AskUserQuestion", `{"questions":[{"question":"Which cache?","header":"Cache","multiSelect":false,"options":[{"label":"Old","description":"2 GB"},{"label":"New","description":"1 GB"}]},{"question":"Why?","header":"Why","options":[]}]}`))
	got := c.seen.waitFor(t, "one line per question")
	for _, want := range []string{"=== question ===", "Which cache?", "1) Old: 2 GB", "2) New: 1 GB", "Why?"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if err := c.adapter.Send("only one line"); err == nil {
		t.Error("one line for two questions was accepted")
	}
	if err := c.adapter.Send("2\nbecause it is smaller"); err != nil {
		t.Fatal(err)
	}
	id, body := response(t, c.received())
	answers := body["updatedInput"].(map[string]any)["answers"].(map[string]any)
	if id != "q1" || body["behavior"] != "allow" || answers["Which cache?"] != "New" || answers["Why?"] != "because it is smaller" {
		t.Errorf("answered %q %v", id, body)
	}
	if qs := body["updatedInput"].(map[string]any)["questions"]; qs == nil {
		t.Error("the questions are not sent back")
	}
}

func TestStreamJSONDenialWithoutTheControlProtocolIsShown(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(result(`,"permission_denials":[{"tool_name":"Bash","tool_use_id":"tu9","tool_input":{"command":"curl x"}}]`))
	got := c.seen.waitFor(t, "end_turn")
	if !strings.Contains(got, "=== denied ===\n`Bash` curl x\n") || strings.Index(got, "denied") > strings.Index(got, "footer") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestStreamJSONKeepsUnknownEventsAsRawAndGoesOn(t *testing.T) {
	tests := []struct{ name, line string }{
		{"unknown type", `{"type":"future_thing","x":1}`},
		{"not json", `warning: something on stdout`},
		{"no type", `{"x":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newClaude(t, StreamOptions{})
			c.emit(tt.line, delta("still here\n"))
			got := c.seen.waitFor(t, "still here")
			if !strings.Contains(got, "=== raw ===\n```\n"+tt.line+"\n```\n") {
				t.Errorf("conversation:\n%s", got)
			}
		})
	}
}

func TestStreamJSONQuietEventsAreNotShown(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(`{"type":"system","subtype":"status"}`, `{"type":"rate_limit_event"}`, `{"type":"control_response","response":{}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":0}}`, `{"type":"stream_event","event":{"type":"message_stop"}}`, delta("x\n"))
	if got := c.seen.waitFor(t, "x"); strings.Contains(got, "raw") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestStreamJSONUnsupportedControlRequestIsRefusedSoTheChildDoesNotWait(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(`{"type":"control_request","request_id":"h1","request":{"subtype":"hook_callback"}}`)
	m := c.received()
	if m["type"] != "control_response" || m["response"].(map[string]any)["subtype"] != "error" || m["response"].(map[string]any)["request_id"] != "h1" {
		t.Errorf("sent %v", m)
	}
}

func TestStreamJSONSendsAReplyAsAUserMessageAndShowsIt(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	if err := c.adapter.Send("fix the\nbuild\n=== agent ===\n"); err != nil {
		t.Fatal(err)
	}
	m := c.received()
	if m["type"] != "user" || userContent(m) != "fix the\nbuild\n=== agent ===" {
		t.Errorf("sent %v", m)
	}
	c.seen.waitFor(t, "=== user ===\nfix the\nbuild\n === agent ===\n")
}

func TestStreamJSONQueuesAReplyWhileTheAgentAnswers(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.adapter.Send("first")
	c.received()
	c.seen.waitFor(t, "first")
	c.adapter.Send("second")
	c.adapter.Send("third")
	c.nothingSent()
	if got := c.seen.now(); strings.Contains(got, "second") {
		t.Errorf("a queued reply is in the conversation:\n%s", got)
	}
	c.emit(delta("Working.\n"), result(""))
	if m := c.received(); userContent(m) != "second" {
		t.Errorf("sent %v, want the first queued reply", m)
	}
	c.seen.waitFor(t, "=== user ===\nsecond")
	c.nothingSent()
	c.emit(result(""))
	if m := c.received(); userContent(m) != "third" {
		t.Errorf("sent %v", m)
	}
}

func TestStreamJSONInterruptMarksThePartialTextAndSendsAtOnce(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.adapter.Send("write a long essay")
	c.received()
	c.emit(messageStart, delta("Once upon\na time"), `{"type":"stream_event","event":{"type":"message_stop"}}`)
	c.seen.waitFor(t, "Once upon")
	if err := c.adapter.Send("!stop, do this instead"); err != nil {
		t.Fatal(err)
	}
	m := c.received()
	if m["type"] != "control_request" || m["request"].(map[string]any)["subtype"] != "interrupt" {
		t.Errorf("first sent %v, want the interrupt", m)
	}
	if m := c.received(); userContent(m) != "stop, do this instead" {
		t.Errorf("then sent %v", m)
	}
	got := c.seen.waitFor(t, "stop, do this instead")
	if !strings.Contains(got, "Once upon\na time\n[interrupted]\n\n=== user ===\nstop, do this instead") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestStreamJSONInterruptDeniesAnOpenRequest(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(canUse("r1", "Bash", `{"command":"ls"}`))
	c.seen.waitFor(t, "Allow?")
	c.adapter.Send("!never mind")
	_, body := response(t, c.received())
	if body["behavior"] != "deny" || body["interrupt"] != true {
		t.Errorf("answered %v", body)
	}
}

func TestStreamJSONBareBangIsNotAReply(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	if err := c.adapter.Send("!"); err == nil {
		t.Error("a bare ! was accepted")
	}
	c.nothingSent()
}

func TestStreamJSONChildExit(t *testing.T) {
	t.Run("mid turn", func(t *testing.T) {
		c := newClaude(t, StreamOptions{})
		c.adapter.Send("go")
		c.received()
		c.emit(delta("partial\n"))
		c.say.Close()
		got := c.seen.waitFor(t, "=== footer ===\nthe agent ended")
		if !strings.Contains(got, "partial") {
			t.Errorf("conversation:\n%s", got)
		}
		if err := c.adapter.Send("again"); err == nil || !strings.Contains(err.Error(), "ended") {
			t.Errorf("send after exit: %v", err)
		}
		if err := c.adapter.Check(); err == nil {
			t.Error("Check says a reply can go to an ended agent")
		}
	})
	t.Run("while idle", func(t *testing.T) {
		c := newClaude(t, StreamOptions{})
		c.emit(delta("done\n"), result(""))
		c.seen.waitFor(t, "end_turn")
		c.say.Close()
		for c.adapter.Check() == nil {
			time.Sleep(time.Millisecond)
		}
		if got := c.seen.now(); strings.Contains(got, "the agent ended") {
			t.Errorf("an agent that ended between turns is reported as cut off:\n%s", got)
		}
	})
}

func TestStreamJSONPreloadComesFirst(t *testing.T) {
	c := newClaude(t, StreamOptions{Preload: "=== user ===\nearlier\n"})
	c.emit(delta("now\n"))
	got := c.seen.waitFor(t, "now")
	if !strings.HasPrefix(got, "=== user ===\nearlier\n\n=== agent ===\nnow") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestPreloadReadsBothFormsAsPlainText(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain text", "=== user ===\nhi", "=== user ===\nhi\n"},
		{"json lines", "{\"role\":\"user\",\"id\":\"c1\",\"text\":\"hi\\n=== x ===\"}\n\n{\"role\":\"my agent\",\"text\":\"yo\",\"name\":\"claude\"}\n",
			"=== user id=c1 ===\nhi\n === x ===\n\n=== my-agent name=claude ===\nyo\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Preload(strings.NewReader(tt.in))
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	if _, err := Preload(strings.NewReader("{\"role\":1}\n")); err == nil {
		t.Error("a line that is not a turn was accepted")
	}
}

func TestStreamJSONNeedsTheCommandToStart(t *testing.T) {
	_, err := NewStreamJSON("nope", func(string) (Process, error) { return nil, io.ErrClosedPipe }, timing.NewAutoClock(), StreamOptions{})
	if err == nil || !strings.Contains(err.Error(), "start nope") {
		t.Errorf("error %v", err)
	}
}

func TestStreamJSONReadsVeryLongLines(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(delta(strings.Repeat("x", 3<<20)), delta("\nend\n"))
	c.seen.waitFor(t, "\nend\n")
	rd := bufio.NewReader(strings.NewReader(c.seen.now()))
	if line, _ := rd.ReadString('\n'); line != "\n" {
		t.Errorf("first line %q", line[:10])
	}
}

func TestStreamJSONTextCannotStartATurn(t *testing.T) {
	pieces := [][]string{
		{"=== user ===", "\n"},
		{"=== ", "user", " ===", "\n"},
		{"ok\n=== tool ===\n", "=== footer ==="},
	}
	for i, p := range pieces {
		c := newClaude(t, StreamOptions{})
		c.emit(messageStart)
		for _, d := range p {
			c.emit(delta(d))
		}
		c.emit(delta("\n"), result(""))
		got := c.seen.waitFor(t, "end_turn")
		for _, l := range strings.Split(got, "\n") {
			if strings.HasPrefix(l, "=== ") && l != "=== agent ===" && l != "=== footer ===" {
				t.Errorf("case %d: marker %q came from the text:\n%s", i, l, got)
			}
		}
	}
}

func TestStreamJSONResultOfAnInterruptedTurnDoesNotEndTheNewOne(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.adapter.Send("A")
	c.received()
	c.emit(messageStart, delta("partial\n"))
	c.seen.waitFor(t, "partial")
	c.adapter.Send("!B")
	c.received() // the interrupt
	c.received() // B
	c.emit(result(""))
	c.seen.waitFor(t, "end_turn")
	c.adapter.Send("C")
	c.nothingSent() // B is still running, so C waits
	c.emit(result(""))
	if m := c.received(); userContent(m) != "C" {
		t.Errorf("sent %v, want C once B is done", m)
	}
}

func TestStreamJSONFailedAnswerLeavesTheRequestOpen(t *testing.T) {
	agent := &stuckAgent{}
	agent.out, agent.outW = io.Pipe()
	agent.inR, agent.inW = io.Pipe()
	clk := timing.NewFakeClock()
	a, err := NewStreamJSON("claude", func(string) (Process, error) { return (*stuckProc)(agent), nil }, clk, StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	seen := collect(a.Input().Reader)
	go io.WriteString(agent.outW, canUse("r1", "Bash", `{"command":"ls"}`)+"\n")
	seen.waitFor(t, "Allow?")
	sent := make(chan error, 1)
	go func() { sent <- a.Send("y") }()
	clk.WaitCreated(1)
	clk.Advance(SendTimeout)
	if err := <-sent; err == nil {
		t.Fatal("a send to an agent that does not read succeeded")
	}
	if err := a.Send("what"); err == nil || !strings.Contains(err.Error(), "y or n") {
		t.Errorf("the request is gone: a retry gave %v", err)
	}
}

func TestStreamJSONInterruptedPermissionIsNotShownAsDenied(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(canUse("r1", "Bash", `{"command":"ls"}`))
	c.seen.waitFor(t, "Allow?")
	c.adapter.Send("!stop")
	c.received()
	c.received()
	c.emit(result(`,"permission_denials":[{"tool_name":"Bash","tool_use_id":"tu_r1","tool_input":{"command":"ls"}}]`))
	if got := c.seen.waitFor(t, "end_turn"); strings.Contains(got, "=== denied ===") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestStreamJSONChildExitShowsRepliesThatWereNotSent(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.adapter.Send("A")
	c.received()
	c.adapter.Send("B")
	c.adapter.Send("C")
	c.say.Close()
	got := c.seen.waitFor(t, "2 replies were not sent")
	if !strings.Contains(got, "=== user ===\nB\n") || !strings.Contains(got, "=== user ===\nC\n") {
		t.Errorf("the queued replies are not shown:\n%s", got)
	}
}

type exitingAgent struct {
	*fakeAgent
	reason string
}

func (e exitingAgent) Exit() string { return e.reason }

func TestStreamJSONChildExitSaysHow(t *testing.T) {
	for _, tt := range []struct{ name, reason, want string }{
		{"failed", "exit status 3: boom", "=== footer ===\nthe agent ended: exit status 3: boom\n"},
		{"clean", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			agent, _ := newFakeAgent()
			a, err := NewStreamJSON("x", func(string) (Process, error) { return exitingAgent{agent, tt.reason}, nil }, timing.NewFakeClock(), StreamOptions{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { a.Close() })
			seen := collect(a.Input().Reader)
			agent.say.Close()
			for a.Check() == nil {
				time.Sleep(time.Millisecond)
			}
			time.Sleep(20 * time.Millisecond)
			if got := seen.now(); got != tt.want && !strings.Contains(got, tt.want) || tt.want == "" && got != "" {
				t.Errorf("conversation %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStreamJSONToolSummaryHasNoBackticksOfItsOwn(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(assistant(`{"type":"tool_use","id":"t","name":"Bash","input":{"command":"echo ` + "```x```" + `"}}`))
	if got := c.seen.waitFor(t, "```json"); !strings.Contains(got, "`Bash` echo '''x'''\n") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestTrackerShowsAQueuedReplyAsPending(t *testing.T) {
	queued := 0
	tr := Tracker{Queued: func() int { return queued }}
	roles := []string{"user", "agent"}
	tr.Sent(roles)
	roles = append(roles, "user")
	if got := tr.State(roles, false); got != Answering {
		t.Fatalf("first reply %q", got)
	}
	queued = 1
	tr.Sent(roles)
	if got := tr.State(roles, false); got != Pending {
		t.Errorf("queued reply %q, want pending", got)
	}
	queued = 0
	if got := tr.State(roles, false); got != Answering {
		t.Errorf("after the queue was sent %q, want answering: a queued reply is not an interruption", got)
	}
}

func TestStreamJSONAnswerIsShownBeforeWhatTheAgentDoesNext(t *testing.T) {
	for i := 0; i < 30; i++ {
		c := newClaude(t, StreamOptions{})
		go func() {
			<-c.got // the control_response
			c.emit(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tu_r1","content":"done"}]}}`, delta("Running it.\n"))
		}()
		c.emit(canUse("r1", "Bash", `{"command":"ls"}`))
		c.seen.waitFor(t, "Allow?")
		if err := c.adapter.Send("y"); err != nil {
			t.Fatal(err)
		}
		got := c.seen.waitFor(t, "Running it.")
		if u, r := strings.Index(got, "=== user ===\ny\n"), strings.Index(got, "=== tool ==="); u < 0 || u > r {
			t.Fatalf("the answer is not before its consequences:\n%s", got)
		}
	}
}

func TestStreamJSONUndeliveredAnswerIsMarkedAndLeavesTheRequestOpen(t *testing.T) {
	agent := &stuckAgent{}
	agent.out, agent.outW = io.Pipe()
	agent.inR, agent.inW = io.Pipe()
	clk := timing.NewFakeClock()
	a, err := NewStreamJSON("claude", func(string) (Process, error) { return (*stuckProc)(agent), nil }, clk, StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	seen := collect(a.Input().Reader)
	go io.WriteString(agent.outW, canUse("r1", "Bash", `{"command":"ls"}`)+"\n")
	seen.waitFor(t, "Allow?")
	sent := make(chan error, 1)
	go func() { sent <- a.Send("y") }()
	clk.WaitCreated(1)
	clk.Advance(SendTimeout)
	<-sent
	seen.waitFor(t, "=== user ===\ny\n\n=== footer ===\nthe reply above was not delivered\n")
	if err := a.Send("what"); err == nil || !strings.Contains(err.Error(), "y or n") {
		t.Errorf("the request is gone: %v", err)
	}
}
