package tui

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/converse"
)

// memAgent is an agent that agrees to everything when the test says so.
type memAgent struct {
	mu       sync.Mutex
	info     converse.Info
	updates  chan converse.Update
	asked    []string // "mode plan", "model haiku", "interrupt"
	askError error    // what the requests themselves return
	busy     bool     // there is something to interrupt
}

func newMemAgent() *memAgent {
	return &memAgent{updates: make(chan converse.Update, 8), busy: true,
		info: converse.Info{Model: "opus", PermissionMode: "default",
			SlashCommands: []string{"compact", "commit", "review"}, TerminalCommands: []string{"doctor"}}}
}

func (a *memAgent) Info() converse.Info {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.info
}

func (a *memAgent) SetMode(mode string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, "mode "+mode)
	return a.askError
}

func (a *memAgent) SetModel(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, "model "+name)
	return a.askError
}

func (a *memAgent) Interrupt() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, "interrupt")
	if !a.busy {
		return errors.New("nothing to interrupt")
	}
	return nil
}

func (a *memAgent) Updates() <-chan converse.Update { return a.updates }

// agree is the agent saying that the change was made.
func (a *memAgent) agree(mode, model string) {
	a.mu.Lock()
	if mode != "" {
		a.info.PermissionMode = mode
	}
	if model != "" {
		a.info.Model = model
	}
	a.mu.Unlock()
	a.updates <- converse.Update{}
}

func (a *memAgent) wasAsked() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.asked)
}

type memReplier struct {
	sent  []string
	unfit error
}

func (r *memReplier) Check() error { return r.unfit }
func (r *memReplier) Append(text string) (string, error) {
	r.sent = append(r.sent, text)
	return "", nil
}

type agentSession struct {
	*followSession
	agent *memAgent
	rep   *memReplier
}

func newAgentSession(t *testing.T) *agentSession {
	t.Helper()
	s := &agentSession{agent: newMemAgent(), rep: &memReplier{}}
	files := []string{"@README.md", "@src/", "@src2/"}
	s.followSession = newFollow(t, followStart, Options{Reply: s.rep, Agent: s.agent, Files: func(prefix string) []string {
		var out []string
		for _, f := range files {
			if strings.HasPrefix(f, prefix) {
				out = append(out, f)
			}
		}
		return out
	}})
	return s
}

// settle runs what the model asked for until it asks for nothing more, as the
// runtime would, feeding the answers back.
func (s *agentSession) settle(cmd tea.Cmd) {
	s.t.Helper()
	for cmd != nil {
		msg := cmd()
		if _, ok := msg.(tea.BatchMsg); ok {
			return
		}
		s.m, cmd = send(s.t, s.m, msg)
	}
}

func (s *agentSession) press(k tea.KeyPressMsg) tea.Cmd {
	var cmd tea.Cmd
	s.m, cmd = send(s.t, s.m, k)
	return cmd
}

func (s *agentSession) typed(text string) {
	s.t.Helper()
	s.m, _ = typeKeys(s.t, s.m, text)
}

// updated feeds the model the agent's next update, which the model waits for.
func (s *agentSession) updated() {
	s.t.Helper()
	s.m, _ = send(s.t, s.m, s.m.waitAgent()())
}

var (
	keyEnterPress = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyTabPress   = tea.KeyPressMsg{Code: tea.KeyTab}
	keyEscPress   = tea.KeyPressMsg{Code: tea.KeyEscape}
)

func TestStatusRowShowsTheAgentsModeAndModelAfterItAgrees(t *testing.T) {
	s := newAgentSession(t)
	if got := s.screen(); !strings.Contains(got, "default · opus") {
		t.Fatalf("status row has no mode and model:\n%s", got)
	}
	s.settle(s.press(tea.KeyPressMsg{Code: 'P', Text: "P"}))
	if got := s.agent.wasAsked(); !slices.Equal(got, []string{"mode acceptEdits"}) {
		t.Errorf("the agent was asked %v", got)
	}
	if got := s.screen(); strings.Contains(got, "acceptEdits") {
		t.Errorf("the mode changed before the agent agreed:\n%s", got)
	}
	s.agent.agree("acceptEdits", "")
	s.updated()
	if got := s.screen(); !strings.Contains(got, "acceptEdits · opus") {
		t.Errorf("status row after the switch:\n%s", got)
	}
}

func TestCycleModeGoesThroughTheModesAndRoundsBack(t *testing.T) {
	s := newAgentSession(t)
	for _, now := range []string{"acceptEdits", "plan", "default"} {
		s.settle(s.press(tea.KeyPressMsg{Code: 'P', Text: "P"}))
		s.agent.agree(now, "")
		s.updated()
	}
	want := []string{"mode acceptEdits", "mode plan", "mode default"}
	if got := s.agent.wasAsked(); !slices.Equal(got, want) {
		t.Errorf("asked %v, want %v", got, want)
	}
}

func TestARefusedChangeKeepsTheOldValueAndSaysWhy(t *testing.T) {
	s := newAgentSession(t)
	s.settle(s.press(tea.KeyPressMsg{Code: 'P', Text: "P"}))
	s.agent.updates <- converse.Update{Err: errors.New("the agent refused: not allowed")}
	s.updated()
	got := s.screen()
	if !strings.Contains(got, "default · opus") || !strings.Contains(got, "the agent refused: not allowed") {
		t.Errorf("status row:\n%s", got)
	}
	s.key("x")
	if strings.Contains(s.screen(), "refused") {
		t.Errorf("the refusal outlived a key:\n%s", s.screen())
	}
}

func TestStatusRowTellsWhenTheRequestCouldNotBeSent(t *testing.T) {
	s := newAgentSession(t)
	s.agent.askError = errors.New("the agent is not reading its input")
	s.settle(s.press(tea.KeyPressMsg{Code: 'P', Text: "P"}))
	if got := s.screen(); !strings.Contains(got, "not reading its input") {
		t.Errorf("status row:\n%s", got)
	}
}

func TestInterruptKeyAsksTheAgentToStop(t *testing.T) {
	tests := []struct {
		name string
		busy bool
		want string
	}{
		{"busy", true, ""},
		{"nothing running", false, "nothing to interrupt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newAgentSession(t)
			s.agent.busy = tt.busy
			s.settle(s.press(tea.KeyPressMsg{Code: 'H', Text: "H"}))
			if got := s.agent.wasAsked(); !slices.Equal(got, []string{"interrupt"}) {
				t.Errorf("asked %v", got)
			}
			if got := s.screen(); tt.want != "" && !strings.Contains(got, tt.want) {
				t.Errorf("status row:\n%s", got)
			}
		})
	}
}

func TestModelKeyOpensThePromptOnModel(t *testing.T) {
	s := newAgentSession(t)
	s.key("O")
	if got := s.screen(); !strings.Contains(got, ":model _") {
		t.Fatalf("prompt:\n%s", got)
	}
	s.typed("haiku")
	s.settle(s.press(keyEnterPress))
	if got := s.agent.wasAsked(); !slices.Equal(got, []string{"model haiku"}) {
		t.Errorf("asked %v", got)
	}
}

func TestSteeringCommands(t *testing.T) {
	tests := []struct {
		line      string
		wantAsked []string
		wantNote  string
	}{
		{":mode plan", []string{"mode plan"}, ""},
		{":mode", nil, "mode: default (default, acceptEdits, plan)"},
		{":mode a b", nil, ":mode takes one mode"},
		{":model sonnet", []string{"model sonnet"}, ""},
		{":model", nil, "model: opus"},
		{":interrupt", []string{"interrupt"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			s := newAgentSession(t)
			s.typed(tt.line)
			s.settle(s.press(keyEnterPress))
			if got := s.agent.wasAsked(); !slices.Equal(got, tt.wantAsked) {
				t.Errorf("asked %v, want %v", got, tt.wantAsked)
			}
			if got := s.screen(); !strings.Contains(got, tt.wantNote) {
				t.Errorf("status row lacks %q:\n%s", tt.wantNote, got)
			}
		})
	}
}

func TestSteeringWithoutAnAgentSaysSo(t *testing.T) {
	s := newFollow(t, followStart, Options{Reply: &memReplier{}})
	for _, k := range []string{"P", "O", "H"} {
		s.key(k)
		if got := s.screen(); !strings.Contains(got, noAgent) {
			t.Errorf("after %s the status row is:\n%s", k, got)
		}
	}
	if got := s.screen(); strings.Contains(got, "default") {
		t.Errorf("a mode is shown without an agent:\n%s", got)
	}
	s.key(":mode plan")
	s.m, _ = send(t, s.m, keyEnterPress)
	if got := s.screen(); !strings.Contains(got, noAgent) {
		t.Errorf("after :mode the status row is:\n%s", got)
	}
}

func TestInlineReplySendsWhatIsTyped(t *testing.T) {
	s := newAgentSession(t)
	s.key("I")
	s.typed("yes, commit them")
	if got := s.screen(); !strings.Contains(got, "reply> yes, commit them_") {
		t.Fatalf("prompt:\n%s", got)
	}
	s.settle(s.press(keyEnterPress))
	if !slices.Equal(s.rep.sent, []string{"yes, commit them"}) {
		t.Errorf("sent %q", s.rep.sent)
	}
	if got := s.screen(); !strings.Contains(got, "reply sent") || strings.Contains(got, "reply>") {
		t.Errorf("after sending:\n%s", got)
	}
}

func TestInlineReplyCancelsAndRemembersWhatWasSent(t *testing.T) {
	s := newAgentSession(t)
	s.key("I")
	s.typed("never mind")
	s.press(keyEscPress)
	s.settle(nil)
	if len(s.rep.sent) != 0 || strings.Contains(s.screen(), "reply>") {
		t.Errorf("esc sent %q, screen:\n%s", s.rep.sent, s.screen())
	}
	s.key("I")
	s.settle(s.press(keyEnterPress)) // an empty reply is not sent
	if len(s.rep.sent) != 0 {
		t.Errorf("an empty reply was sent: %q", s.rep.sent)
	}
	s.key("I")
	s.typed("one")
	s.settle(s.press(keyEnterPress))
	s.key("I")
	s.press(tea.KeyPressMsg{Code: tea.KeyUp})
	if got := s.screen(); !strings.Contains(got, "reply> one_") {
		t.Errorf("history up:\n%s", got)
	}
}

func TestInlineReplyIsRefusedWhereReplyIs(t *testing.T) {
	s := newFollow(t, followStart, Options{Reply: &memReplier{unfit: errors.New("the agent has ended")}})
	s.key("I")
	if got := s.screen(); !strings.Contains(got, "cannot reply here: the agent has ended") || strings.Contains(got, "reply>") {
		t.Errorf("status row:\n%s", got)
	}
}

func TestTabCompletesSlashCommandsAndFiles(t *testing.T) {
	tests := []struct {
		name, typed, want, wantChoices string
	}{
		{"one command completes and ends in a space", "/rev", "reply> /review _", ""},
		{"several complete what they share and are listed", "/co", "reply> /com_", "/commit  /compact"},
		{"nothing matches", "/zzz", "reply> /zzz_", ""},
		{"terminal-only commands are not offered", "/doc", "reply> /doc_", ""},
		{"a slash later in the reply is not a command", "see /rev", "reply> see /rev_", ""},
		{"a file completes", "read @REA", "reply> read @README.md _", ""},
		{"a folder keeps the cursor inside", "read @src/", "reply> read @src/_", ""},
		{"several files", "read @s", "reply> read @src_", "@src/  @src2/"},
		{"a plain word is left alone", "hello", "reply> hello_", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newAgentSession(t)
			s.key("I")
			s.typed(tt.typed)
			s.press(keyTabPress)
			got := s.screen()
			if !strings.Contains(got, tt.want) {
				t.Errorf("want %q on the screen:\n%s", tt.want, got)
			}
			if tt.wantChoices != "" && !strings.Contains(got, tt.wantChoices) {
				t.Errorf("want the choices %q on the screen:\n%s", tt.wantChoices, got)
			}
			if tt.wantChoices == "" && strings.Contains(got, "  /c") {
				t.Errorf("choices listed:\n%s", got)
			}
		})
	}
}

func TestReaderWithoutAnAgentKeepsItsStatusRow(t *testing.T) {
	s := newFollow(t, followStart, Options{Reply: &memReplier{}})
	if got := s.screen(); strings.Contains(got, "default") || strings.Contains(got, " · opus") {
		t.Errorf("status row shows an agent:\n%s", got)
	}
}

func TestTabCutsTheSharedStartAtACharacterNotAByte(t *testing.T) {
	for _, tt := range []struct{ name, typed string }{{"commands", "/"}, {"paths", "@"}} {
		t.Run(tt.name, func(t *testing.T) {
			s := newAgentSession(t)
			s.agent.info.SlashCommands = []string{"é1", "è2"}
			s.m.opts.Files = func(string) []string { return []string{"@é1", "@è2"} }
			s.key("I")
			s.typed(tt.typed)
			s.press(keyTabPress)
			got := s.screen()
			if strings.ContainsRune(got, '\uFFFD') || !strings.Contains(got, "reply> "+tt.typed+"_") || !strings.Contains(got, "é1  ") && !strings.Contains(got, "è2") {
				t.Errorf("screen after Tab:\n%s", got)
			}
			s.typed("é1")
			s.settle(s.press(keyEnterPress))
			for _, sent := range s.rep.sent {
				if !utf8.ValidString(sent) {
					t.Errorf("sent invalid UTF-8: %q", sent)
				}
			}
		})
	}
}
