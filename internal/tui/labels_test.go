package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	labelrec "github.com/charlesrobsampson/osmo/internal/convo"
)

// labelBook keeps the labels it is given, as a file would.
type labelBook struct {
	got  []labelrec.Label
	fail error
}

func (b *labelBook) Record(l labelrec.Label) error {
	if b.fail != nil {
		return b.fail
	}
	b.got = append(b.got, l)
	return nil
}

const labelTalk = "=== user id=u1 ===\nFix the build please\n=== agent id=a1 ===\nI changed two files. Shall I commit them?\n=== agent id=a2 decision ===\nWhich one do you prefer?\n=== user id=u2 ===\nPlain statement\n"

// Seek targets, found from the turns so the test does not count words.
func (s *followSession) turnStart(i int) int {
	return ext[followState](s.m, followExt).turns[i].Words.Start
}

// press types a key and runs what the model asks for, as the runtime would.
func (s *followSession) press(k string) {
	s.t.Helper()
	for _, r := range k {
		var cmd tea.Cmd
		s.m, cmd = typeKeys(s.t, s.m, string(r))
		s.run(cmd)
	}
}

func TestLabelKeys(t *testing.T) {
	tests := []struct {
		name   string
		turn   int // index of the turn the reader is in
		keys   string
		want   []labelrec.Verdict
		status string
	}{
		{"right on a guess", 1, "c", []labelrec.Verdict{labelrec.Right}, "marked right"},
		{"wrong on a guess", 1, "x", []labelrec.Verdict{labelrec.Wrong}, "marked wrong"},
		{"the other key later is a second label", 1, "cx", []labelrec.Verdict{labelrec.Right, labelrec.Wrong}, "marked wrong"},
		{"the same key twice writes once", 1, "cc", []labelrec.Verdict{labelrec.Right}, "already marked right"},
		{"a turn the author marked needs no label", 2, "c", nil, "only a turn marked ? can be labelled"},
		{"an unmarked turn", 0, "x", nil, "only a turn marked ? can be labelled"},
		{"a last unmarked turn", 3, "c", nil, "only a turn marked ? can be labelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			book := &labelBook{}
			s := newFollow(t, labelTalk, Options{Labeler: book})
			s.m.engine.Seek(s.turnStart(tt.turn))
			s.press(tt.keys)
			var got []labelrec.Verdict
			for _, l := range book.got {
				got = append(got, l.Verdict)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("recorded %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("recorded %v, want %v", got, tt.want)
				}
			}
			if !strings.Contains(s.screen(), tt.status) {
				t.Errorf("status row does not say %q:\n%s", tt.status, s.screen())
			}
		})
	}
}

func TestLabelHoldsTheTurn(t *testing.T) {
	book := &labelBook{}
	s := newFollow(t, labelTalk, Options{Labeler: book})
	s.m.engine.Seek(s.turnStart(1))
	s.press("c")
	if len(book.got) != 1 {
		t.Fatalf("recorded %d labels", len(book.got))
	}
	l := book.got[0]
	if l.ID != "a1" || l.Turn != 1 || l.Source != labelrec.Manual || l.Text != "I changed two files. Shall I commit them?" {
		t.Errorf("label %+v", l)
	}
}

func TestLabelFollowsTheTreeCursor(t *testing.T) {
	book := &labelBook{}
	s := newFollow(t, labelTalk, Options{Labeler: book})
	s.m.engine.Seek(s.turnStart(0))
	s.m, _ = typeKeys(t, s.m, "tj")
	s.press("x")
	if len(book.got) != 1 || book.got[0].ID != "a1" {
		t.Errorf("recorded %+v, want a label on a1", book.got)
	}
}

func TestLabelNeedsWhatItNeeds(t *testing.T) {
	book := &labelBook{}
	t.Run("a host with no labeler", func(t *testing.T) {
		s := newFollow(t, labelTalk, Options{})
		s.m.engine.Seek(s.turnStart(1))
		s.press("c")
		if !strings.Contains(s.screen(), "keeps no labels") {
			t.Errorf("status row:\n%s", s.screen())
		}
	})
	t.Run("no followed conversation", func(t *testing.T) {
		m, _, _ := newTest(t, "Shall I commit them?")
		m.opts.Labeler = book
		m, _ = typeKeys(t, m, "c")
		if len(book.got) != 0 || !strings.Contains(m.Render(), "labels need a followed") {
			t.Errorf("recorded %v; screen:\n%s", book.got, m.Render())
		}
	})
}

func TestLabelFailureNeverStopsTheReader(t *testing.T) {
	book := &labelBook{fail: errors.New("disk full")}
	s := newFollow(t, labelTalk, Options{Labeler: book})
	s.m.engine.Seek(s.turnStart(1))
	s.press("c")
	if !strings.Contains(s.screen(), "label not saved: disk full") {
		t.Errorf("status row:\n%s", s.screen())
	}
	s.key("l") // the reader still answers keys
	book.fail = nil
	s.press("c")
	if len(book.got) != 1 {
		t.Errorf("recorded %d after the disk came back, want 1", len(book.got))
	}
}

func TestAFailedAssumedLabelIsTriedAgain(t *testing.T) {
	book := &labelBook{fail: errors.New("disk full")}
	s := newFollow(t, labelTalk, Options{Labeler: book, AssumeRightAfter: 5 * time.Second})
	s.goTo(1)
	s.clk.Advance(10 * time.Second)
	s.tick()
	if len(book.got) != 0 || !strings.Contains(s.screen(), "label not saved") {
		t.Fatalf("recorded %v; screen:\n%s", book.got, s.screen())
	}
	book.fail = nil
	s.tick()
	s.tick()
	if len(book.got) != 1 || book.got[0].Source != labelrec.Assumed {
		t.Errorf("recorded %+v, want one assumed label after the disk came back", book.got)
	}
}

func TestNothingIsRecordedWithoutALabel(t *testing.T) {
	book := &labelBook{}
	s := newFollow(t, labelTalk, Options{Labeler: book})
	for _, k := range []string{"G", "gg", "]", "[", "l", "h", "space", "tj"} {
		s.key(k)
	}
	s.append("=== agent id=a3 ===\nShall I push?\n")
	s.m, _ = send(t, s.m, saveTickMsg{owner: s.m.engine})
	s.m, _ = send(t, s.m, labelTickMsg{owner: s.m.engine})
	if len(book.got) != 0 {
		t.Errorf("recorded %+v without a label", book.got)
	}
}

func TestAssumeRightAfter(t *testing.T) {
	none := []labelrec.Source{}
	tests := []struct {
		name  string
		after time.Duration
		run   func(*followSession)
		want  []labelrec.Source
	}{
		{"off (the default) writes nothing, however long", 0, func(s *followSession) {
			s.clk.Advance(24 * time.Hour)
			s.tick()
		}, none},
		{"on, not long enough", 10 * time.Second, func(s *followSession) {
			s.clk.Advance(9 * time.Second)
			s.tick()
		}, none},
		{"on, long enough: written once", 10 * time.Second, func(s *followSession) {
			s.clk.Advance(10 * time.Second)
			s.tick()
			s.clk.Advance(time.Minute)
			s.tick()
		}, []labelrec.Source{labelrec.Assumed}},
		{"a manual label wins", 10 * time.Second, func(s *followSession) {
			s.press("x")
			s.clk.Advance(time.Minute)
			s.tick()
		}, []labelrec.Source{labelrec.Manual}},
		{"a manual label after an assumed one is still written", 10 * time.Second, func(s *followSession) {
			s.clk.Advance(time.Minute)
			s.tick()
			s.press("x")
		}, []labelrec.Source{labelrec.Assumed, labelrec.Manual}},
		{"time away from the turn does not count", 10 * time.Second, func(s *followSession) {
			s.clk.Advance(6 * time.Second)
			s.goTo(0)
			s.clk.Advance(time.Minute)
			s.tick()
		}, none},
		{"coming back resumes the count", 10 * time.Second, func(s *followSession) {
			s.clk.Advance(6 * time.Second)
			s.goTo(0)
			s.clk.Advance(time.Minute)
			s.goTo(1)
			s.clk.Advance(5 * time.Second)
			s.tick()
		}, []labelrec.Source{labelrec.Assumed}},
		{"a turn nobody guessed is never assumed", 10 * time.Second, func(s *followSession) {
			s.goTo(3)
			s.clk.Advance(time.Minute)
			s.tick()
		}, none},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			book := &labelBook{}
			s := newFollow(t, labelTalk, Options{Labeler: book, AssumeRightAfter: tt.after})
			s.goTo(1)
			tt.run(s)
			got := []labelrec.Source{}
			for _, l := range book.got {
				got = append(got, l.Source)
				if l.Source == labelrec.Assumed && l.Verdict != labelrec.Right {
					t.Errorf("assumed label %+v is not right", l)
				}
			}
			if len(got) != len(tt.want) {
				t.Fatalf("recorded %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("recorded %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// goTo puts the reader in turn i and lets the model see it.
func (s *followSession) goTo(i int) {
	s.t.Helper()
	s.m.engine.Seek(s.turnStart(i))
	s.m, _ = send(s.t, s.m, tea.WindowSizeMsg{Width: 60, Height: 12})
}

// tick lets the assume setting look at the clock and runs what it asks for.
func (s *followSession) tick() {
	s.t.Helper()
	var cmd tea.Cmd
	s.m, cmd = send(s.t, s.m, labelTickMsg{owner: s.m.engine})
	s.run(cmd)
}

// run feeds the answers of commands back. The timer of the next tick never
// answers in time, and is dropped.
func (s *followSession) run(cmd tea.Cmd) {
	s.t.Helper()
	if cmd == nil {
		return
	}
	answer := make(chan tea.Msg, 1)
	go func() { answer <- cmd() }()
	select {
	case msg := <-answer:
		switch msg := msg.(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				s.run(c)
			}
		case labeledMsg:
			var next tea.Cmd
			s.m, next = send(s.t, s.m, msg)
			s.run(next)
		}
	case <-time.After(20 * time.Millisecond):
	}
}
