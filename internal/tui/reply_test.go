package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/keys"
)

// fileReplier adds replies to a real file in a temporary directory.
type fileReplier struct {
	path, role string
	calls      int
	fail       error
	unfit      error // what Check says
}

func (r *fileReplier) Check() error { return r.unfit }

func (r *fileReplier) Append(text string) (string, error) {
	r.calls++
	if r.fail != nil {
		return "", r.fail
	}
	return convo.AppendReply(r.path, convo.Options{}, convo.Reply{Role: r.role, Text: text})
}

// fakeEditor stands in for the person's editor: it keeps the request it got and
// answers with what the test says the person wrote.
type fakeEditor struct {
	reqs   []edit.Request
	answer edittea.DoneMsg
}

func (f *fakeEditor) open(req edit.Request) tea.Cmd {
	f.reqs = append(f.reqs, req)
	return func() tea.Msg { return f.answer }
}

type replySession struct {
	*followSession
	file   string
	editor *fakeEditor
	rep    *fileReplier
}

func newReply(t *testing.T, text, role string) *replySession {
	t.Helper()
	file := filepath.Join(t.TempDir(), "talk")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &replySession{file: file, editor: &fakeEditor{}, rep: &fileReplier{path: file, role: role}}
	r.followSession = newFollow(t, text, Options{Reply: r.rep, Edit: r.editor.open})
	return r
}

// reply presses the reply key, lets the editor answer, and runs what the model
// asks for next, as the runtime would.
func (r *replySession) reply(answer edittea.DoneMsg) {
	r.t.Helper()
	r.editor.answer = answer
	var cmd tea.Cmd
	r.m, cmd = typeKeys(r.t, r.m, "a")
	for cmd != nil {
		var msg tea.Msg = cmd()
		if _, ok := msg.(tea.BatchMsg); ok {
			return
		}
		r.m, cmd = send(r.t, r.m, msg)
	}
}

func (r *replySession) disk() string {
	b, err := os.ReadFile(r.file)
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

func TestReplyAppendsTheTurn(t *testing.T) {
	r := newReply(t, followStart, "user")
	r.reply(edittea.DoneMsg{Result: edit.Result{Text: "Yes, commit them.\n", Changed: true}})
	if got, want := r.disk(), followStart+"\n=== user id=u1 ===\nYes, commit them.\n"; got != want {
		t.Errorf("file:\n%q\nwant:\n%q", got, want)
	}
	if !strings.Contains(r.screen(), "replied as u1") {
		t.Errorf("status row does not say it:\n%s", r.screen())
	}
	r.key("x")
	if strings.Contains(r.screen(), "replied as") {
		t.Errorf("the note outlived a key:\n%s", r.screen())
	}
}

func TestReplyQuotesTheTurnTheReaderIsIn(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*replySession)
		want  string
		not   string
	}{
		{"first turn", func(r *replySession) { r.m.engine.Seek(1) }, "Replying to user\n\nFix the build please", "I changed"},
		{"second turn", func(r *replySession) { r.m.engine.Seek(6) }, "Replying to agent\n\nI changed two files. Shall I commit them?", "Fix the build"},
		{"tree cursor beats the reader", func(r *replySession) {
			r.m.engine.Seek(1)
			r.m, _ = typeKeys(t, r.m, "tj")
		}, "Replying to agent", "Fix the build"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newReply(t, followStart, "user")
			tt.setup(r)
			r.reply(edittea.DoneMsg{Result: edit.Result{Cancelled: true}})
			if len(r.editor.reqs) != 1 {
				t.Fatalf("editor opened %d times, want 1", len(r.editor.reqs))
			}
			got := r.editor.reqs[0].Context
			if !strings.Contains(got, tt.want) || strings.Contains(got, tt.not) {
				t.Errorf("context %q, want it to hold %q and not %q", got, tt.want, tt.not)
			}
		})
	}
}

func TestReplyQuoteShowsTheTurnId(t *testing.T) {
	r := newReply(t, "=== charles id=c1 ===\nHello.\n", "charles")
	r.reply(edittea.DoneMsg{Result: edit.Result{Cancelled: true}})
	if got := r.editor.reqs[0].Context; !strings.HasPrefix(got, "Replying to charles (c1)") {
		t.Errorf("context %q", got)
	}
}

func TestReplyWritesNothing(t *testing.T) {
	tests := []struct {
		name   string
		answer edittea.DoneMsg
		note   string
	}{
		{"cancelled", edittea.DoneMsg{Result: edit.Result{Cancelled: true, Text: "half"}}, "reply cancelled"},
		{"empty", edittea.DoneMsg{Result: edit.Result{Text: ""}}, "reply cancelled"},
		{"only spaces", edittea.DoneMsg{Result: edit.Result{Text: " \n\t\n"}}, "reply cancelled"},
		{"no editor", edittea.DoneMsg{Err: edit.ErrNoEditor}, "no editor found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newReply(t, followStart, "user")
			r.reply(tt.answer)
			if r.disk() != followStart || r.rep.calls != 0 {
				t.Errorf("file changed or written to: %q", r.disk())
			}
			if !strings.Contains(r.screen(), tt.note) {
				t.Errorf("status row lacks %q:\n%s", tt.note, r.screen())
			}
			r.reply(edittea.DoneMsg{Result: edit.Result{Text: "now"}})
			if !strings.Contains(r.disk(), "now") {
				t.Error("the reader did not go on to take a reply after the failure")
			}
		})
	}
}

func TestReplyWriteFailureOnlyShows(t *testing.T) {
	r := newReply(t, followStart, "user")
	r.rep.fail = errors.New("disk is full")
	r.reply(edittea.DoneMsg{Result: edit.Result{Text: "hello"}})
	if !strings.Contains(r.screen(), "reply not saved: disk is full") {
		t.Errorf("status row:\n%s", r.screen())
	}
	if r.m.engine.Pos() < 0 {
		t.Error("reader stopped")
	}
}

func TestReplyIsOffWithoutAFile(t *testing.T) {
	tests := []struct {
		name string
		opts Options
		want string
	}{
		{"no replier", Options{ReplyWhy: "a pipe has no file"}, "a pipe has no file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ed := &fakeEditor{}
			tt.opts.Edit = ed.open
			s := newFollow(t, followStart, tt.opts)
			s.key("a")
			if len(ed.reqs) != 0 || !strings.Contains(s.screen(), tt.want) {
				t.Errorf("editor opened %d times; screen:\n%s", len(ed.reqs), s.screen())
			}
		})
	}
	// A plain document is not a conversation.
	m := newPresetModel(t, 80, 24)
	m, _ = typeKeys(t, m, "a")
	if !strings.Contains(m.Render(), "osmo --follow") {
		t.Errorf("a document does not say reply needs --follow:\n%s", m.Render())
	}
}

func TestReplyChecksTheFileBeforeTheEditorOpens(t *testing.T) {
	r := newReply(t, followStart, "user")
	r.rep.unfit = errors.New("it is a tool transcript")
	r.m, _ = typeKeys(t, r.m, "a")
	if len(r.editor.reqs) != 0 || !strings.Contains(r.screen(), "cannot reply here: it is a tool transcript") {
		t.Errorf("editor opened %d times; screen:\n%s", len(r.editor.reqs), r.screen())
	}
}

func TestReplyKeyOpensOneEditorAtATime(t *testing.T) {
	r := newReply(t, followStart, "user")
	r.editor.answer = edittea.DoneMsg{Result: edit.Result{Cancelled: true}}
	r.m, _ = typeKeys(t, r.m, "a")
	r.m, _ = typeKeys(t, r.m, "a")
	if len(r.editor.reqs) != 1 || !strings.Contains(r.screen(), "already open") {
		t.Errorf("editor opened %d times; screen:\n%s", len(r.editor.reqs), r.screen())
	}
}

func TestReplyPausesTheReader(t *testing.T) {
	r := newReply(t, followStart, "user")
	r.m, _ = send(t, r.m, space)
	if !r.m.Playing() {
		t.Fatal("not playing")
	}
	r.editor.answer = edittea.DoneMsg{Result: edit.Result{Cancelled: true}}
	r.m, _ = typeKeys(t, r.m, "a")
	if r.m.Playing() {
		t.Error("the reader kept playing while the editor is open")
	}
}

func TestReplyKeyCanBeRebound(t *testing.T) {
	km, err := keys.FromConfig("home", map[string][]string{"reply": {"u"}})
	if err != nil {
		t.Fatal(err)
	}
	r := newReply(t, followStart, "user")
	r.m = r.m.WithKeymap(km)
	r.editor.answer = edittea.DoneMsg{Result: edit.Result{Cancelled: true}}
	r.m, _ = typeKeys(t, r.m, "a")
	if len(r.editor.reqs) != 0 {
		t.Error("the old key still replies")
	}
	r.m, _ = typeKeys(t, r.m, "u")
	if len(r.editor.reqs) != 1 {
		t.Error("the new key does not reply")
	}
}

func TestReplyIsListedInTheHelp(t *testing.T) {
	m := helpScreen(t, 100, 130)
	if got := m.Render(); !strings.Contains(got, "a reply") {
		t.Errorf("the help does not list the reply key:\n%s", got)
	}
}

func TestReplyNoteShowsNextToTheFollowNotes(t *testing.T) {
	// A bad line is a standing note of the follow status; the reply's answer still shows.
	r := newReply(t, `{"role":"user","text":"hello there"}`+"\n{bad\n", "user")
	if !strings.Contains(r.screen(), "unreadable") {
		t.Fatalf("the follow note is not there to compete:\n%s", r.screen())
	}
	r.reply(edittea.DoneMsg{Result: edit.Result{Cancelled: true}})
	if got := r.screen(); !strings.Contains(got, "reply cancelled") {
		t.Errorf("the reply note is hidden:\n%s", got)
	}
}

func TestReplyIgnoresAnEditorItDidNotOpen(t *testing.T) {
	r := newReply(t, followStart, "user")
	var cmd tea.Cmd
	r.m, cmd = send(t, r.m, edittea.DoneMsg{Result: edit.Result{Text: "someone else's text"}})
	if cmd != nil {
		cmd() // the write is in the command, so run it before looking at the file
	}
	if r.rep.calls != 0 || r.disk() != followStart {
		t.Errorf("a foreign editor result became a reply: %q", r.disk())
	}
}

// sendingReplier hands replies to a sender that knows no file, as a --send
// command does: the turn shows up in the conversation later, written by others.
type sendingReplier struct {
	sent  []string
	track converse.Tracker
}

func (r *sendingReplier) Check() error               { return nil }
func (r *sendingReplier) Tracker() *converse.Tracker { return &r.track }
func (r *sendingReplier) Append(text string) (string, error) {
	r.sent = append(r.sent, text)
	return "", nil
}

func TestReplyShowsWhereASentReplyStands(t *testing.T) {
	rep := &sendingReplier{}
	ed := &fakeEditor{}
	s := newFollow(t, followStart, Options{Reply: rep, Edit: ed.open})
	ed.answer = edittea.DoneMsg{Result: edit.Result{Text: "Yes, commit them.\n", Changed: true}}
	var cmd tea.Cmd
	s.m, cmd = typeKeys(t, s.m, "a")
	for cmd != nil {
		s.m, cmd = send(t, s.m, cmd())
	}
	if len(rep.sent) != 1 || rep.sent[0] != "Yes, commit them.\n" {
		t.Fatalf("sent %q", rep.sent)
	}
	steps := []struct{ name, more, want, notWant string }{
		{"sent, not in the conversation yet", "", "reply pending", "replied as"},
		{"in the conversation", "\n=== user id=u1 ===\nYes, commit them.\n", "reply answering", "reply pending"},
		{"answered", "\n=== agent id=a2 ===\nDone.\n", "2 new turns", "reply answering"},
	}
	for _, st := range steps {
		if st.more != "" {
			s.append(st.more)
		} else {
			s.key("x")
		}
		if got := s.screen(); !strings.Contains(got, st.want) || strings.Contains(got, st.notWant) {
			t.Errorf("%s: want %q and not %q on the status row:\n%s", st.name, st.want, st.notWant, got)
		}
	}
}

func TestReplyIsNotTakenForATurnTheAgentWroteFirst(t *testing.T) {
	rep := &sendingReplier{}
	ed := &fakeEditor{answer: edittea.DoneMsg{Result: edit.Result{Text: "Yes.\n", Changed: true}}}
	s := newFollow(t, followStart, Options{Reply: rep, Edit: ed.open})
	var cmd tea.Cmd
	s.m, cmd = typeKeys(t, s.m, "a")
	for cmd != nil {
		s.m, cmd = send(t, s.m, cmd())
	}
	s.append("\n=== agent id=a2 ===\nOne more thing.\n")
	if got := s.screen(); !strings.Contains(got, "reply pending") {
		t.Errorf("an agent turn was taken for the reply:\n%s", got)
	}
	s.append("\n=== user id=u1 ===\nYes.\n")
	if got := s.screen(); !strings.Contains(got, "reply answering") {
		t.Errorf("the reply is in the conversation:\n%s", got)
	}
}

func TestReplyNotSentShowsNoState(t *testing.T) {
	rep := &sendingReplier{}
	ed := &fakeEditor{answer: edittea.DoneMsg{Result: edit.Result{Cancelled: true}}}
	s := newFollow(t, followStart, Options{Reply: rep, Edit: ed.open})
	var cmd tea.Cmd
	s.m, cmd = typeKeys(t, s.m, "a")
	for cmd != nil {
		s.m, cmd = send(t, s.m, cmd())
	}
	if got := s.screen(); len(rep.sent) != 0 || strings.Contains(got, "reply pending") {
		t.Errorf("sent %q, screen:\n%s", rep.sent, got)
	}
}

// agentReply is a reply session with an agent, so I is there to fall back on.
func newAgentReply(t *testing.T, withAgent bool) *replySession {
	t.Helper()
	file := filepath.Join(t.TempDir(), "talk")
	if err := os.WriteFile(file, []byte(followStart), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &replySession{file: file, editor: &fakeEditor{}, rep: &fileReplier{path: file, role: "user"}}
	opts := Options{Reply: r.rep, Edit: r.editor.open}
	if withAgent {
		opts.Agent = newMemAgent()
	}
	r.followSession = newFollow(t, followStart, opts)
	r.m, _ = send(t, r.m, tea.WindowSizeMsg{Width: 100, Height: 12})
	return r
}

func TestReplyEditorProblemsNameTheFixAndKeepTheSession(t *testing.T) {
	tests := []struct {
		name      string
		answer    edittea.DoneMsg
		agent     bool
		want      string
		notWanted string
	}{
		{"no editor, agent", edittea.DoneMsg{Err: edit.ErrNoEditor}, true, "no editor found: set $VISUAL or $EDITOR, or use I to reply in place", ""},
		{"no editor, no agent", edittea.DoneMsg{Err: edit.ErrNoEditor}, false, "no editor found: set $VISUAL or $EDITOR", "use I"},
		{"detaches", edittea.DoneMsg{Err: fmt.Errorf("%w", edit.ErrEditorDetaches)}, true, "use I to reply in place", ""},
		{"exit status", edittea.DoneMsg{Result: edit.Result{Cancelled: true, Text: "half"}, Exit: 3}, true, "editor exited with status 3: reply not sent", "reply cancelled"},
		{"stopped", edittea.DoneMsg{Result: edit.Result{Cancelled: true}, Exit: -1}, true, "editor was stopped: reply not sent", "reply cancelled"},
		{"other failure", edittea.DoneMsg{Err: errors.New("run editor: boom")}, true, "reply: run editor: boom", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newAgentReply(t, tt.agent)
			r.reply(tt.answer)
			screen := r.screen()
			if !strings.Contains(screen, tt.want) || (tt.notWanted != "" && strings.Contains(screen, tt.notWanted)) {
				t.Errorf("status row should say %q and not %q:\n%s", tt.want, tt.notWanted, screen)
			}
			if r.disk() != followStart || r.rep.calls != 0 {
				t.Errorf("something was written: %q", r.disk())
			}
			r.reply(edittea.DoneMsg{Result: edit.Result{Text: "now"}})
			if !strings.Contains(r.disk(), "now") {
				t.Error("the session did not stay open for the next reply")
			}
		})
	}
}

func TestReplyAsksForNoFallbackEditor(t *testing.T) {
	r := newAgentReply(t, true)
	r.reply(edittea.DoneMsg{Result: edit.Result{Cancelled: true}})
	if len(r.editor.reqs) != 1 || !r.editor.reqs[0].NoFallback {
		t.Errorf("requests: %+v, want one with NoFallback so an unset VISUAL does not open vi", r.editor.reqs)
	}
}

func TestKeysHelpSaysWhenAAndIWork(t *testing.T) {
	r := newAgentReply(t, true)
	got := strings.Join(r.m.helpLines(), "\n")
	for _, want := range []string{"a reply (opens your editor: needs $VISUAL or $EDITOR)", "I reply inline (one line in place: works with any agent)"} {
		if !strings.Contains(got, want) {
			t.Errorf("keys help lacks %q:\n%s", want, got)
		}
	}
}
