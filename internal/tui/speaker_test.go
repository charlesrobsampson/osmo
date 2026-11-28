package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func speakerModel(t *testing.T, mode convo.Speaker, label bool, color bool) (Model, *convo.Follower) {
	t.Helper()
	src, err := convo.NewFollowerWith(convo.Options{Speaker: mode, Names: map[string]string{"user": "charley"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Write([]byte("=== user ===\nhello there\n=== agent name=claude ===\nhi back\n")); err != nil {
		t.Fatal(err)
	}
	res := src.Result()
	clk := timing.NewFakeClock()
	m := New(res.Doc(), timing.New(res.Doc(), timing.DefaultConfig(), clk), Options{Clock: clk, Conversation: res, SpeakerLabel: label, Color: color})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 12})
	return m, src
}

func TestLabelShowsWhoSpokeAboveTheWord(t *testing.T) {
	m, src := speakerModel(t, convo.SpeakerLabel, true, false)
	turns := src.Result().Turns()
	tests := []struct {
		name string
		pos  int
		want string
	}{
		{"first turn", turns[0].Words.Start, "from: charley"},
		{"inside the first turn", turns[0].Words.End - 1, "from: charley"},
		{"second turn", turns[1].Words.Start, "from: claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m.engine.Seek(tt.pos)
			rows := strings.Split(m.Render(), "\n")
			label := -1
			for i, r := range rows {
				if strings.Contains(r, tt.want) {
					label = i
				}
			}
			if label < 0 {
				t.Fatalf("no %q on screen:\n%s", tt.want, m.Render())
			}
			if strings.Contains(m.Render(), "\x1b[") {
				t.Errorf("the plain-text path has escape codes")
			}
			word := m.word()
			wordRow := -1
			for i, r := range rows {
				if i > label && strings.Contains(r, word) {
					wordRow = i
					break
				}
			}
			if wordRow < 0 {
				t.Errorf("the word %q is not below the label:\n%s", word, m.Render())
			}
		})
	}
}

func TestLabelIsNotAWord(t *testing.T) {
	m, src := speakerModel(t, convo.SpeakerLabel, true, false)
	if got := m.doc.WordCount(); got != 4 {
		t.Fatalf("document has %d words, want 4: hello there hi back", got)
	}
	if got := src.Result().Turns()[1].Words.Start; got != 2 {
		t.Errorf("second turn starts at word %d, want 2", got)
	}
}

func TestNoLabelUnlessAsked(t *testing.T) {
	for _, mode := range []convo.Speaker{convo.SpeakerWords, convo.SpeakerOff} {
		m, _ := speakerModel(t, mode, false, true)
		if strings.Contains(m.Render(), "charley") {
			t.Errorf("mode %v shows a label:\n%s", mode, m.Render())
		}
	}
}

func TestLabelOfAnAppendedTurn(t *testing.T) {
	m, src := speakerModel(t, convo.SpeakerLabel, true, false)
	if err := src.Write([]byte("=== commodore ===\nsalute\n")); err != nil {
		t.Fatal(err)
	}
	m, _ = send(t, m, FollowMsg{Result: src.Result()})
	m.engine.Seek(src.Result().Turns()[2].Words.Start)
	if !strings.Contains(m.Render(), "from: commodore") {
		t.Errorf("the appended turn has no label:\n%s", m.Render())
	}
}

func TestLabelLeftOutWhenThereIsNoRoom(t *testing.T) {
	m, _ := speakerModel(t, convo.SpeakerLabel, true, false)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 3})
	if got := len(strings.Split(m.Render(), "\n")); got != 3 {
		t.Fatalf("%d rows, want exactly 3", got)
	}
}
