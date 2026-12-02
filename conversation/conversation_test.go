package conversation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/follow"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/reader"
)

type fakeClock struct{ *timing.FakeClock }

func (c fakeClock) NewTimer(d time.Duration) reader.Timer { return c.FakeClock.NewTimer(d) }

// fakeAgent is the other side in memory: what the person sends is shown as a
// user turn, and the test writes the agent's turns.
type fakeAgent struct {
	mu      sync.Mutex
	sent    []string
	closed  int
	failing error
	out     *io.PipeWriter
	in      *io.PipeReader
}

func newFakeAgent() *fakeAgent {
	a := &fakeAgent{}
	a.in, a.out = io.Pipe()
	return a
}

func (a *fakeAgent) Input() converse.Input { return converse.Input{Reader: a.in} }
func (a *fakeAgent) Check() error          { return nil }

func (a *fakeAgent) Send(text string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failing != nil {
		return a.failing
	}
	a.sent = append(a.sent, text)
	go fmt.Fprintf(a.out, "=== user ===\n%s\n\n", text)
	return nil
}

func (a *fakeAgent) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed++
	a.out.Close()
	return nil
}

func (a *fakeAgent) says(text string) { go fmt.Fprintf(a.out, "=== agent ===\n%s\n\n", text) }

func (a *fakeAgent) replies() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.sent)
}

// host does what Bubble Tea does with commands: runs each and hands the
// message it gives back to Update.
type host struct {
	t     *testing.T
	c     Model
	inbox chan tea.Msg
	done  []DoneMsg
	quits int
}

func newHost(t *testing.T, o Options) *host {
	t.Helper()
	c, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	c.SetSize(60, 12)
	h := &host{t: t, c: c, inbox: make(chan tea.Msg, 256)}
	t.Cleanup(func() { h.c.Close() })
	h.run(c.Init())
	return h
}

func (h *host) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
			for i := range v.Len() {
				h.run(v.Index(i).Interface().(tea.Cmd))
			}
			return
		}
		h.inbox <- msg
	}()
}

func (h *host) send(msg tea.Msg) {
	h.t.Helper()
	switch msg := msg.(type) {
	case tea.QuitMsg:
		h.quits++
	case DoneMsg:
		h.done = append(h.done, msg)
	}
	c, cmd := h.c.Update(msg)
	h.c = c
	h.run(cmd)
}

func (h *host) settle() {
	h.t.Helper()
	for {
		select {
		case msg := <-h.inbox:
			h.send(msg)
		case <-time.After(60 * time.Millisecond):
			return
		}
	}
}

func (h *host) press(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		switch k {
		case "enter":
			h.send(tea.KeyPressMsg{Code: tea.KeyEnter})
		case "ctrl+d":
			h.send(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
		default:
			for _, r := range k {
				h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
	}
	h.settle()
}

func options(a *fakeAgent) Options {
	return Options{ID: "nav", Adapter: a, Clock: fakeClock{timing.NewAutoClock()}}
}

func TestSeedIsSentOnceAndShownAsTheFirstTurn(t *testing.T) {
	a := newFakeAgent()
	o := options(a)
	o.Seed = "Review the cache plan"
	h := newHost(t, o)
	h.settle()
	h.c.Focus()
	h.send(tea.WindowSizeMsg{Width: 30, Height: 8})
	h.c.SetSize(40, 9)
	h.press("j")
	h.c.Blur()
	h.c.Focus()
	h.settle()
	if got := a.replies(); !slices.Equal(got, []string{"Review the cache plan"}) {
		t.Fatalf("sent %q, want the seed once", got)
	}
	if view := h.c.Render(); !strings.Contains(view, "Review") {
		t.Errorf("the seed is not shown as a turn:\n%s", view)
	}
}

func TestNoSeedSendsNothing(t *testing.T) {
	a := newFakeAgent()
	h := newHost(t, options(a))
	h.settle()
	if got := a.replies(); len(got) != 0 {
		t.Fatalf("sent %q, want nothing", got)
	}
}

func TestASeedThatFailsIsSaidAndTheConversationGoesOn(t *testing.T) {
	a := newFakeAgent()
	a.failing = errors.New("agent is gone")
	o := options(a)
	o.Seed = "hello"
	h := newHost(t, o)
	h.c.Focus()
	h.settle()
	if view := h.c.Render(); !strings.Contains(view, "reply not sent: agent is gone") {
		t.Errorf("the failed seed is not said:\n%s", view)
	}
	a.says("still here")
	h.settle()
	if view := h.c.Render(); !strings.Contains(view, "still") {
		t.Errorf("the conversation stopped after the failed seed:\n%s", view)
	}
}

func TestEndingKeys(t *testing.T) {
	tests := []struct {
		name   string
		focus  bool
		keys   []string
		want   []DoneMsg
		wantDo bool
	}{
		{"ctrl+d", true, []string{"ctrl+d"}, []DoneMsg{{ID: "nav", Reason: Quit}}, true},
		{"q", true, []string{"q"}, []DoneMsg{{ID: "nav", Reason: Quit}}, true},
		{":q", true, []string{":", "q", "enter"}, []DoneMsg{{ID: "nav", Reason: Quit}}, true},
		{":q! leaves the place", true, []string{":", "q", "!", "enter"}, []DoneMsg{{ID: "nav", Reason: QuitWithoutSaving}}, true},
		{"not focused, the host keeps ctrl+d", false, []string{"ctrl+d"}, nil, false},
		{"not focused, the host keeps q", false, []string{"q"}, nil, false},
		{"ctrl+d while typing a reply is text", true, []string{"I", "ctrl+d"}, nil, false},
		{"ctrl+d while typing a command is text", true, []string{":", "ctrl+d"}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newFakeAgent()
			h := newHost(t, options(a))
			if tt.focus {
				h.c.Focus()
			}
			h.press(tt.keys...)
			if len(h.done) != len(tt.want) {
				t.Fatalf("done %+v, want %+v", h.done, tt.want)
			}
			for i, d := range h.done {
				if d.ID != tt.want[i].ID || d.Reason != tt.want[i].Reason {
					t.Errorf("done %+v, want %+v", d, tt.want[i])
				}
			}
			if h.quits != 0 {
				t.Errorf("the component ended the program %d times", h.quits)
			}
		})
	}
}

func TestDoneStillComesAfterTheReplyPromptIsClosed(t *testing.T) {
	a := newFakeAgent()
	h := newHost(t, options(a))
	h.c.Focus()
	h.press("I", "ctrl+d")
	h.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	h.press("ctrl+d")
	if len(h.done) != 1 {
		t.Fatalf("done %+v, want one after the prompt was left", h.done)
	}
}

func TestInlineReplyReachesTheAgent(t *testing.T) {
	a := newFakeAgent()
	h := newHost(t, options(a))
	h.c.Focus()
	h.press("I", "what next?", "enter")
	if got := a.replies(); !slices.Equal(got, []string{"what next?"}) {
		t.Fatalf("sent %q", got)
	}
	if view := h.c.Render(); !strings.Contains(view, "reply sent") {
		t.Errorf("the send is not said:\n%s", view)
	}
}

func TestEditorReplyUsesTheHostsEditor(t *testing.T) {
	tests := []struct {
		name string
		done edittea.DoneMsg
		want []string
		note string
	}{
		{"written", edittea.DoneMsg{Result: edit.Result{Text: "from the editor"}}, []string{"from the editor"}, "reply sent"},
		{"cancelled", edittea.DoneMsg{Result: edit.Result{Cancelled: true}}, nil, "reply cancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newFakeAgent()
			o := options(a)
			var asked []edit.Request
			o.Edit = func(req edit.Request) tea.Cmd {
				asked = append(asked, req)
				return func() tea.Msg { return tt.done }
			}
			h := newHost(t, o)
			h.c.Focus()
			h.press("a")
			if len(asked) != 1 {
				t.Fatalf("the host's editor was asked %d times, want 1", len(asked))
			}
			if got := a.replies(); !slices.Equal(got, tt.want) {
				t.Errorf("sent %q, want %q", got, tt.want)
			}
			if view := h.c.Render(); !strings.Contains(view, tt.note) {
				t.Errorf("missing %q:\n%s", tt.note, view)
			}
		})
	}
}

func TestCopyGoesToTheHostsClipboard(t *testing.T) {
	a := newFakeAgent()
	var copied []string
	o := options(a)
	o.Clipboard = func(text string) error { copied = append(copied, text); return nil }
	h := newHost(t, o)
	a.says("alpha beta gamma.")
	h.settle()
	h.c.Focus()
	h.press("y", "p")
	if len(copied) != 1 || !strings.Contains(copied[0], "alpha") {
		t.Fatalf("clipboard got %q, want the paragraph", copied)
	}
}

func TestTwoConversationsDoNotMixTheirMessages(t *testing.T) {
	a, b := newFakeAgent(), newFakeAgent()
	oa, ob := options(a), options(b)
	ob.ID = "other"
	ha, hb := newHost(t, oa), newHost(t, ob)
	ha.c.Focus()
	hb.c.Focus()
	ha.press("ctrl+d")
	hb.settle()
	if len(ha.done) != 1 || ha.done[0].ID != "nav" || len(hb.done) != 0 {
		t.Fatalf("done %+v and %+v", ha.done, hb.done)
	}
}

func TestCloseStopsTheAgentOnce(t *testing.T) {
	a := newFakeAgent()
	h := newHost(t, options(a))
	for range 3 {
		if err := h.c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if a.closed != 1 {
		t.Fatalf("adapter closed %d times, want 1", a.closed)
	}
}

func TestNewWithoutAnAdapterIsAnError(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("want an error")
	}
}

func TestAnAdapterThatCannotBeFollowedIsClosed(t *testing.T) {
	a := newFakeAgent()
	_, err := New(Options{Adapter: file{a}})
	if err == nil {
		t.Fatal("want an error for a file that is not there")
	}
	if a.closed != 1 {
		t.Fatalf("adapter closed %d times, want 1", a.closed)
	}
}

// file is an adapter whose conversation is a path that does not exist.
type file struct{ *fakeAgent }

func (file) Input() converse.Input { return converse.Input{Path: "/nonexistent/conversation.txt"} }

func TestTheInjectedClockPacesFollowingAFile(t *testing.T) {
	path := t.TempDir() + "/thread.txt"
	write := func(text string) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		f.WriteString(text)
	}
	write("=== agent ===\nfirst turn\n")
	clk := timing.NewFakeClock()
	h := newHost(t, Options{ID: "nav", Adapter: File(path, "", nil), Clock: fakeClock{clk}})
	h.c.Focus()
	h.settle()
	write("\n=== agent ===\nsecond turn\n")
	h.settle()
	if strings.Contains(h.c.Render(), "second") {
		t.Fatal("the new turn showed before the clock ran a poll")
	}
	clk.Advance(follow.Poll)
	h.settle()
	if !strings.Contains(h.c.Render(), "2 turns") && !strings.Contains(h.c.Render(), "new turn") {
		t.Errorf("the new turn did not arrive after a poll:\n%s", h.c.Render())
	}
}

// memStore keeps what a host would: positions by key, and labels.
type memStore struct {
	mu     sync.Mutex
	places map[string]reader.Position
	labels []Label
}

func (s *memStore) Load(key string, words int) (reader.Position, bool) {
	p, ok := s.places[key]
	p.Pos = min(p.Pos, words)
	return p, ok
}

func (s *memStore) Save(key string, p reader.Position) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.places[key] = p
	return nil
}

func (s *memStore) Record(l Label) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.labels = append(s.labels, l)
	return nil
}

// positionsOnly is a store with no labels: its own Record hides the promoted
// one, so it is not a LabelStore.
type positionsOnly struct{ *memStore }

func (positionsOnly) Record() {}

func TestTheHostsStoreKeepsSpeedAndPlace(t *testing.T) {
	store := &memStore{places: map[string]reader.Position{"thread": {WPM: 450}}}
	o := options(newFakeAgent())
	o.Store, o.Key = store, "thread"
	h := newHost(t, o)
	h.c.Focus()
	h.settle()
	if view := h.c.Render(); !strings.Contains(view, "450 wpm") {
		t.Fatalf("the saved speed was not used:\n%s", view)
	}
	h.press("f")
	h.press("q")
	if got := store.places["thread"]; got.WPM <= 450 {
		t.Errorf("saved %+v, want the changed speed kept under the host's key", got)
	}
}

func TestLabelsGoToTheHostsStoreOrTheKeysSayThereAreNone(t *testing.T) {
	tests := []struct {
		name  string
		store reader.Store
		want  []Label
		note  string
	}{
		{"a store that keeps labels", &memStore{places: map[string]reader.Position{}}, []Label{{Turn: 0, Verdict: "right", Source: "manual"}}, "marked right"},
		{"a store that keeps places only", positionsOnly{&memStore{places: map[string]reader.Position{}}}, nil, "keeps no labels"},
		{"no store", nil, nil, "keeps no labels"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newFakeAgent()
			o := options(a)
			o.Store, o.Key = tt.store, "thread"
			o.Read.Patterns = []*regexp.Regexp{regexp.MustCompile(`\?\s*$`)}
			h := newHost(t, o)
			a.says("Shall I commit them?")
			h.settle()
			h.c.Focus()
			h.press("c")
			if view := h.c.Render(); !strings.Contains(view, tt.note) {
				t.Errorf("missing %q:\n%s", tt.note, view)
			}
			if m, ok := tt.store.(*memStore); ok && !slices.Equal(m.labels, tt.want) {
				t.Errorf("labels %+v, want %+v", m.labels, tt.want)
			}
		})
	}
}
