package tui

import (
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

const followStart = "=== user ===\nFix the build please\n=== agent ===\nI changed two files. Shall I commit them?\n"

var followGuess = []*regexp.Regexp{regexp.MustCompile(`(?i)\bshall i\b`)}

// followSession is a model following text that a test appends to.
type followSession struct {
	t   *testing.T
	m   Model
	src *convo.Follower
	clk *timing.FakeClock
}

func newFollow(t *testing.T, text string, opts Options) *followSession {
	t.Helper()
	src := convo.NewFollower(convo.Auto, followGuess)
	if err := src.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	res := src.Result()
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	opts.Clock, opts.Conversation = clk, res
	m := New(res.Doc(), timing.New(res.Doc(), cfg, clk), opts)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 12})
	return &followSession{t: t, m: m, src: src, clk: clk}
}

// append writes more text and tells the model, the way a feed would.
func (s *followSession) append(text string) tea.Cmd {
	s.t.Helper()
	if err := s.src.Write([]byte(text)); err != nil {
		s.t.Fatal(err)
	}
	var cmd tea.Cmd
	s.m, cmd = send(s.t, s.m, FollowMsg{Result: s.src.Result()})
	return cmd
}

func (s *followSession) key(k string) {
	s.t.Helper()
	s.m, _ = typeKeys(s.t, s.m, k)
}

func (s *followSession) screen() string { return s.m.Render() }

func TestAppendingLeavesTheReaderAlone(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*followSession) tea.Cmd // leaves the reader somewhere; returns the pending wait
	}{
		{"paused at the start", func(*followSession) tea.Cmd { return nil }},
		{"paused mid turn", func(s *followSession) tea.Cmd { s.m.engine.Seek(6); return nil }},
		{"paused in the last turn", func(s *followSession) tea.Cmd { s.m.engine.Seek(9); return nil }},
		{"flowing", func(s *followSession) tea.Cmd {
			s.m.engine.Seek(2)
			var cmd tea.Cmd
			s.m, cmd = send(s.t, s.m, space)
			return cmd
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newFollow(t, followStart, Options{})
			wait := tt.setup(s)
			pos, word, part, playing := s.m.engine.Pos(), s.m.word(), s.m.engine.Part(), s.m.Playing()
			before := s.screen()

			s.append("=== user ===\nYes\n=== agent ===\nDone and pushed.\n")

			if s.m.engine.Pos() != pos || s.m.word() != word || s.m.engine.Part() != part {
				t.Fatalf("reader moved: pos %d→%d word %q→%q", pos, s.m.engine.Pos(), word, s.m.word())
			}
			if s.m.Playing() != playing {
				t.Fatalf("Playing = %v, was %v", s.m.Playing(), playing)
			}
			if strings.Split(s.screen(), "\n")[wordRow(12)] != strings.Split(before, "\n")[wordRow(12)] {
				t.Fatalf("the word row changed:\n%s\nto\n%s", before, s.screen())
			}
			if wait != nil {
				// The wait that was running carries on from where it was, into the new words.
				s.m, _ = send(t, s.m, finish(t, wait, s.clk, 1, 10*time.Second))
				if s.m.engine.Pos() != pos+1 {
					t.Fatalf("Pos = %d after the word, want %d", s.m.engine.Pos(), pos+1)
				}
			}
		})
	}
}

func TestFlowingReadsOnIntoAppendedWords(t *testing.T) {
	s := newFollow(t, "=== agent ===\none two\n", Options{})
	s.m.engine.Seek(1)
	var cmd tea.Cmd
	s.m, cmd = send(t, s.m, space)
	s.append("=== user ===\nthree four\n")
	// The word "two" was the last of the text; now it is not, and the reader goes on.
	msg := finish(t, cmd, s.clk, 1, 10*time.Second)
	s.m, cmd = send(t, s.m, msg)
	if s.m.engine.Pos() != 2 || !s.m.Playing() {
		t.Fatalf("Pos %d playing %v, want 2 and playing", s.m.engine.Pos(), s.m.Playing())
	}
	if cmd == nil {
		t.Fatal("no wait for the next word")
	}
}

func TestNewTurnCount(t *testing.T) {
	steps := []struct {
		do   func(*followSession)
		want string
	}{
		{func(*followSession) {}, ""},
		{func(s *followSession) { s.append("=== user ===\nGo on\n") }, "1 new turn"},
		{func(s *followSession) { s.append("=== agent ===\nSure\n=== tool ===\nok\n") }, "3 new turns"},
		{func(s *followSession) { s.m.engine.Seek(s.m.heading(2).Pos) }, "2 new turns"},
		{func(s *followSession) { s.key("G") }, ""},
		{func(s *followSession) { s.append("=== user ===\nMore\n") }, "1 new turn"},
		{func(s *followSession) { s.key("G") }, ""},
	}
	s := newFollow(t, followStart, Options{})
	for i, st := range steps {
		st.do(s)
		last := lastRow(s.m)
		if (st.want == "") == strings.Contains(last, "new turn") || !strings.Contains(last, st.want) {
			t.Fatalf("step %d: last row %q, want it to say %q", i, last, st.want)
		}
	}
}

func TestLatestTurnKey(t *testing.T) {
	s := newFollow(t, followStart+"=== user ===\nok\n", Options{})
	s.key("G")
	if want := s.m.heading(2).Pos; s.m.engine.Pos() != want {
		t.Fatalf("G went to %d, want the last turn at %d", s.m.engine.Pos(), want)
	}
	s.key("gg")
	if s.m.engine.Pos() != 0 {
		t.Fatalf("gg went to %d", s.m.engine.Pos())
	}
}

func TestBottomKeyWithoutFollowIsTheLastWord(t *testing.T) {
	m, e, _ := newTest(t, "one two three")
	m, _ = typeKeys(t, m, "G")
	if e.Pos() != 2 {
		t.Fatalf("G went to %d, want 2", e.Pos())
	}
	m, _ = typeKeys(t, m, "]")
	if e.Pos() != 2 || strings.Contains(m.Render(), "new turn") {
		t.Fatal("the decision keys or the note show without follow mode")
	}
}

func TestDecisionKeys(t *testing.T) {
	text := "=== user ===\nq\n=== agent decision ===\nfirst?\n=== tool ===\nx\n=== agent ===\nShall I go?\n=== agent ===\nplain\n"
	pos := func(s *followSession, turn int) int { return s.m.heading(turn).Pos }
	tests := []struct {
		name string
		from int // turn
		keys string
		want int // turn
	}{
		{"next from the start", 0, "]", 1},
		{"next skips unmarked", 1, "]", 3},
		{"next wraps", 3, "]", 1},
		{"next from after the last", 4, "]", 1},
		{"previous", 3, "[", 1},
		{"previous wraps", 1, "[", 3},
		{"previous from the end", 4, "[", 3},
		{"count of two", 0, "]]", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newFollow(t, text, Options{})
			s.m.engine.Seek(pos(s, tt.from))
			s.key(tt.keys)
			if got, want := s.m.engine.Pos(), pos(s, tt.want); got != want {
				t.Fatalf("at %d, want turn %d at %d", got, tt.want, want)
			}
		})
	}
	t.Run("no marked turn", func(t *testing.T) {
		s := newFollow(t, "=== user ===\na\n=== agent ===\nb.\n", Options{})
		s.key("]")
		s.key("[")
		if s.m.engine.Pos() != 0 {
			t.Fatalf("moved to %d", s.m.engine.Pos())
		}
	})
}

func TestTreeMarksTurns(t *testing.T) {
	text := "=== agent decision ===\nShall I go?\n=== agent ===\nShall I stop?\n=== agent ===\nDone.\n"
	s := newFollow(t, text, Options{})
	s.key("t")
	got := s.screen()
	for _, want := range []string{"- ! agent", "- ? agent", "- agent"} {
		if !strings.Contains(got, want) {
			t.Fatalf("tree lacks %q:\n%s", want, got)
		}
	}
	// Said beats guessed: the first turn matches the pattern too and keeps its !.
	if strings.Count(got, "? agent") != 1 {
		t.Fatalf("an explicit mark was also guessed:\n%s", got)
	}
}

func TestTreeMarksHaveTheirOwnColors(t *testing.T) {
	theme := DefaultTheme()
	theme.Decision, theme.Guess = 202, 33
	s := newFollow(t, "=== agent decision ===\nGo?\n=== agent ===\nShall I stop?\n", Options{Color: true, Theme: theme})
	s.key("t")
	var said, guessed string
	for _, l := range strings.Split(s.screen(), "\n") {
		switch {
		case strings.Contains(l, "! agent"):
			said = l
		case strings.Contains(l, "? agent"):
			guessed = l
		}
	}
	if !strings.Contains(said, "38;5;202") || !strings.Contains(guessed, "38;5;33") {
		t.Fatalf("colors missing:\n%q\n%q", said, guessed)
	}
}

func TestEndOfStream(t *testing.T) {
	s := newFollow(t, followStart, Options{})
	s.m, _ = send(t, s.m, FollowMsg{Result: s.src.Result(), Ended: true})
	if !strings.Contains(lastRow(s.m), followEndNote) {
		t.Fatalf("last row %q lacks %q", lastRow(s.m), followEndNote)
	}
	s.key("G")
	if s.m.engine.Pos() != s.m.heading(1).Pos {
		t.Fatal("G does not work after the stream ended")
	}
	s.key("[")
	if s.m.engine.Pos() != s.m.heading(1).Pos { // only turn 1 is marked, and the reader is at it
		t.Fatalf("[ moved to %d", s.m.engine.Pos())
	}
	s.m, _ = send(t, s.m, FollowMsg{Err: errTest})
	if !strings.Contains(lastRow(s.m), "follow stopped: "+errTest.Error()) {
		t.Fatalf("last row %q lacks the error", lastRow(s.m))
	}
}

type testError string

func (e testError) Error() string { return string(e) }

const errTest = testError("read failed")

type queueFeed struct{ msgs []FollowMsg }

func (f *queueFeed) Next() FollowMsg {
	m := f.msgs[0]
	f.msgs = f.msgs[1:]
	return m
}

func TestTheModelAsksForTheNextChangeAfterEachOne(t *testing.T) {
	feed := &queueFeed{msgs: []FollowMsg{{}, {Ended: true}}}
	s := newFollow(t, followStart, Options{Feed: feed})
	cmd := s.m.Init()
	var msgs []tea.Msg
	for cmd != nil {
		msg := cmd()
		if b, ok := msg.(tea.BatchMsg); ok { // Init batches the save timer with the feed
			cmd = nil
			for _, c := range b {
				if c == nil {
					continue
				}
				if fm, ok := c().(FollowMsg); ok {
					msgs = append(msgs, fm)
					s.m, cmd = send(t, s.m, fm)
				}
			}
			continue
		}
		fm, ok := msg.(FollowMsg)
		if !ok {
			t.Fatalf("unexpected message %T", msg)
		}
		msgs = append(msgs, fm)
		s.m, cmd = send(t, s.m, fm)
	}
	if len(msgs) != 2 || len(feed.msgs) != 0 {
		t.Fatalf("handled %d changes, %d left", len(msgs), len(feed.msgs))
	}
}

func TestResetKeepsAValidPlace(t *testing.T) {
	s := newFollow(t, followStart, Options{})
	s.m.engine.Seek(s.m.doc.WordCount())
	fresh := convo.NewFollower(convo.Auto, followGuess)
	_ = fresh.Write([]byte("=== agent ===\nshort\n=== user ===\nnew\n"))
	s.m, _ = send(t, s.m, FollowMsg{Result: fresh.Result(), Reset: true})
	if pos := s.m.engine.Pos(); pos < 0 || pos > 2 {
		t.Fatalf("Pos %d outside the new text of 2 words", pos)
	}
	if s.m.Playing() {
		t.Fatal("still playing after the source was replaced")
	}
	if !strings.Contains(s.screen(), "short") && !strings.Contains(s.screen(), "new") {
		t.Fatalf("the new text is not shown:\n%s", s.screen())
	}
}

func TestKeysPaneNamesTheDecisionKeys(t *testing.T) {
	m, _, _ := newTest(t, "one two")
	var entries []string
	for _, g := range m.keyGroups() {
		if g.name == "follow" {
			for _, e := range g.entries {
				entries = append(entries, e.text)
			}
		}
	}
	if got := strings.Join(entries, "|"); got != "[ decision prev|] decision next" {
		t.Fatalf("keys pane lists %q", got)
	}
}

type showFeed struct {
	queueFeed
	shown []string
}

func (f *showFeed) SetShow(show string) { f.shown = append(f.shown, show) }

func TestSetFollowShowTellsTheFeed(t *testing.T) {
	feed := &showFeed{}
	fs := newFakeSettings()
	fs.vals["follow.show"] = "text"
	s := newFollow(t, followStart, Options{Feed: feed, Settings: fs})
	s.m, _ = command(t, s.m, "set follow.show=tools")
	if len(feed.shown) != 1 || feed.shown[0] != "tools" {
		t.Fatalf("feed told %q, want [tools]", feed.shown)
	}
}

func TestReshapedConversationKeepsTheReadersTurn(t *testing.T) {
	text := "{\"type\":\"user\",\"uuid\":\"u1\",\"message\":{\"content\":\"first question\"}}\n" +
		"{\"type\":\"assistant\",\"uuid\":\"a1\",\"message\":{\"id\":\"m1\",\"content\":[{\"type\":\"tool_use\",\"name\":\"Bash\",\"input\":{\"command\":\"ls\"}}]}}\n" +
		"{\"type\":\"assistant\",\"uuid\":\"a2\",\"message\":{\"id\":\"m2\",\"content\":[{\"type\":\"text\",\"text\":\"the answer is here\"}]}}\n"
	src, _ := convo.NewFollowerWith(convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}})
	_ = src.Write([]byte(text))
	res := src.Result()
	clk := timing.NewFakeClock()
	m := New(res.Doc(), timing.New(res.Doc(), timing.DefaultConfig(), clk), Options{Clock: clk, Conversation: res})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 12})
	m.engine.Seek(res.Turns()[1].Words.Start) // in the agent turn that answers

	src.SetShow(convo.ShowTools)
	m, _ = send(t, m, FollowMsg{Result: src.Result(), Reshaped: true})
	turns := src.Result().Turns()
	if got, want := m.engine.Pos(), turns[2].Words.Start; got != want {
		t.Errorf("Pos %d after the tool turn appeared, want %d: the start of the turn the reader was in", got, want)
	}
}

func TestSwitchedFileIsSaidAndReadFromItsStart(t *testing.T) {
	s := newFollow(t, followStart, Options{})
	s.m.engine.Seek(5)
	fresh := convo.NewFollower(convo.Auto, nil)
	_ = fresh.Write([]byte("=== user ===\nnew session starts here\n"))
	s.m, _ = send(t, s.m, FollowMsg{Result: fresh.Result(), Reset: true, Switched: "b.jsonl"})
	if got := s.m.engine.Pos(); got != 0 {
		t.Errorf("Pos %d, want the start of the new file", got)
	}
	if !strings.Contains(lastRow(s.m), "following b.jsonl") {
		t.Errorf("last row %q does not say which file is followed", lastRow(s.m))
	}
}

func TestUnreadableLinesAndSkippedRecordsAreOnTheStatusRow(t *testing.T) {
	src, _ := convo.NewFollowerWith(convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}})
	_ = src.Write([]byte("{\"type\":\"user\",\"uuid\":\"u\",\"message\":{\"content\":\"hi\"}}\nnot json\n{\"type\":\"weird\"}\n"))
	res := src.Result()
	s := newFollow(t, followStart, Options{})
	s.m, _ = send(t, s.m, FollowMsg{Result: res, Reset: true})
	if row := lastRow(s.m); !strings.Contains(row, "1 unreadable line, the first is line 2") || !strings.Contains(row, "1 skipped") {
		t.Errorf("last row %q lacks the problem and the skipped count", row)
	}
}
