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

var clockTime = regexp.MustCompile(`\d\d:\d\d`)

const claudeSession = `{"type":"user","uuid":"u1","sessionId":"s1","timestamp":"2026-01-01T14:32:05.250Z","message":{"role":"user","content":"Please list the files."}}
{"type":"assistant","uuid":"a1","sessionId":"s1","timestamp":"2026-01-01T14:33:00.000Z","message":{"id":"m1","model":"claude-x","role":"assistant","content":[{"type":"text","text":"Two files."}]}}
`

// timesModel follows text read with o, one day on from the fake clock's start
// when later is set, in a screen width wide, with the tree open.
func timesModel(t *testing.T, text string, o convo.Options, opts Options, width int, later time.Duration) Model {
	t.Helper()
	src, err := convo.NewFollowerWith(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	res := src.Result()
	clk := timing.NewFakeClock()
	clk.Advance(later)
	opts.Clock, opts.Conversation = clk, res
	m := New(res.Doc(), timing.New(res.Doc(), timing.DefaultConfig(), clk), opts)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: width, Height: 12})
	m, _ = typeKeys(t, m, "t")
	return m
}

func TestTimesShowInTheTreeAndTheChat(t *testing.T) {
	claude := convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}, Speaker: convo.SpeakerLabel}
	tests := []struct {
		name  string
		text  string
		o     convo.Options
		later time.Duration
		pos   func(*convo.Result) int
		tree  []string // rows of the tree, in order
		chat  string   // the label above the word; "" for none
	}{
		{"claude code session", claudeSession, claude, 0, nil,
			[]string{"user", "14:32", "agent", "14:33"}, "from: user (14:32)"},
		{"thread file with time attributes", "=== user time=2026-01-01T09:05:00Z ===\nhello there\n=== agent time=2026-01-01T09:06:00Z ===\nhi back\n",
			convo.Options{Speaker: convo.SpeakerLabel}, 0, nil, []string{"09:05", "09:06"}, "from: user (09:05)"},
		{"date when the day changes and when it is not today",
			"=== user time=2026-01-02T23:58:00Z ===\none\n=== agent time=2026-01-03T00:05:00Z ===\ntwo\n=== user time=2026-01-03T00:07:00Z ===\nthree\n",
			convo.Options{Speaker: convo.SpeakerLabel}, 48 * time.Hour, nil, []string{"Jan 2 23:58", "Jan 3 00:05", "00:07"}, "from: user (Jan 2 23:58)"},
		{"another year is spelled out",
			"=== user time=2025-12-31T23:58:00Z ===\none\n", convo.Options{Speaker: convo.SpeakerLabel}, 0, nil, []string{"2025-12-31 23:58"}, "from: user (2025-12-31 23:58)"},
		{"a turn with no time shows none among turns that have one",
			"=== user time=2026-01-01T09:05:00Z ===\none\n=== agent ===\ntwo\n", convo.Options{Speaker: convo.SpeakerLabel}, 0,
			func(r *convo.Result) int { return r.Turns()[1].Words.Start }, []string{"09:05"}, "from: agent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := timesModel(t, tt.text, tt.o, Options{Timestamps: true, SpeakerLabel: true}, 80, tt.later)
			if tt.pos != nil {
				m.engine.Seek(tt.pos(m.opts.Conversation))
			}
			screen := m.Render()
			for _, want := range tt.tree {
				if !strings.Contains(screen, want) {
					t.Errorf("no %q on screen:\n%s", want, screen)
				}
			}
			if !strings.Contains(screen, tt.chat) {
				t.Errorf("no label %q on screen:\n%s", tt.chat, screen)
			}
			if strings.Contains(screen, "\x1b[") {
				t.Errorf("the plain-text path has escape codes")
			}
		})
	}
}

func TestTimesAreLeftOutWhenNoneIsKnown(t *testing.T) {
	text := "=== user ===\nhello there\n=== agent ===\nhi back\n"
	m := timesModel(t, text, convo.Options{Speaker: convo.SpeakerLabel}, Options{Timestamps: true, SpeakerLabel: true}, 80, 0)
	if got := clockTime.FindString(m.Render()); got != "" {
		t.Errorf("a time %q on screen with none known:\n%s", got, m.Render())
	}
	if !strings.Contains(m.Render(), "from: user") {
		t.Errorf("the label went with the time:\n%s", m.Render())
	}
}

func TestTimesFollowTheSettingAndTheKey(t *testing.T) {
	text := "=== user time=2026-01-01T09:05:00Z ===\nhello there\n"
	tests := []struct {
		name string
		on   bool
		keys string
		want bool
	}{
		{"config on", true, "", true},
		{"config off", false, "", false},
		{"key turns them off", true, "gm", false},
		{"key turns them on", false, "gm", true},
		{"key twice is back", true, "gmgm", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := timesModel(t, text, convo.Options{Speaker: convo.SpeakerLabel}, Options{Timestamps: tt.on, SpeakerLabel: true}, 80, 0)
			m, _ = typeKeys(t, m, tt.keys)
			if got := strings.Contains(m.Render(), "09:05"); got != tt.want {
				t.Errorf("time shown = %v, want %v:\n%s", got, tt.want, m.Render())
			}
			if got := strings.Contains(m.Render(), "from: user (09:05)"); got != tt.want {
				t.Errorf("label has the time = %v, want %v:\n%s", got, tt.want, m.Render())
			}
		})
	}
}

func TestSpeakerWordsHaveNoTimeInTheReader(t *testing.T) {
	text := "=== user time=2026-01-01T09:05:00Z ===\nhello there\n"
	m := timesModel(t, text, convo.Options{Speaker: convo.SpeakerWords}, Options{Timestamps: true}, 80, 0)
	if strings.Contains(m.Render(), "(09:05)") {
		t.Errorf("the reader shows the time beside words that already say the speaker:\n%s", m.Render())
	}
}

func TestNarrowSpaceDropsTheTimeBeforeTheTitle(t *testing.T) {
	text := "=== reviewer-agent time=2026-01-01T09:05:00Z ===\nhello there\n"
	wide := timesModel(t, text, convo.Options{}, Options{Timestamps: true}, 120, 0)
	if !strings.Contains(wide.Render(), "09:05 reviewer-agent") {
		t.Fatalf("wide tree lacks the time and the title:\n%s", wide.Render())
	}
	narrow := timesModel(t, text, convo.Options{}, Options{Timestamps: true}, 60, 0)
	if strings.Contains(narrow.Render(), "09:05") || !strings.Contains(narrow.Render(), "reviewer-agent") {
		t.Errorf("a narrow tree should keep the whole title and no time:\n%s", narrow.Render())
	}
}

func TestFollowedTurnsKeepTheirTimeWhenMoreArrives(t *testing.T) {
	src, err := convo.NewFollowerWith(convo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Write([]byte("=== user time=2026-01-01T09:05:00Z ===\nhello\n")); err != nil {
		t.Fatal(err)
	}
	res := src.Result()
	clk := timing.NewFakeClock()
	m := New(res.Doc(), timing.New(res.Doc(), timing.DefaultConfig(), clk), Options{Clock: clk, Conversation: res, Timestamps: true})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})
	m, _ = typeKeys(t, m, "t")
	if err := src.Write([]byte("=== agent time=2026-01-01T09:06:00Z ===\nhi\n")); err != nil {
		t.Fatal(err)
	}
	m, _ = send(t, m, FollowMsg{Result: src.Result()})
	for _, want := range []string{"09:05", "09:06"} {
		if !strings.Contains(m.Render(), want) {
			t.Errorf("no %q after more arrived:\n%s", want, m.Render())
		}
	}
}

func TestNarrowReaderDropsTheTimeFromTheLabelKeepsTheName(t *testing.T) {
	text := "=== commodore time=2026-01-01T09:05:00Z ===\nhello there\n"
	label := "from: commodore"
	tests := []struct {
		name     string
		width    int
		wantTime bool
	}{
		{"room for both", len(label+" (09:05)") + 2, true},
		{"just under both", len(label+" (09:05)") - 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := timesModel(t, text, convo.Options{Speaker: convo.SpeakerLabel}, Options{Timestamps: true, SpeakerLabel: true}, tt.width, 0)
			m, _ = typeKeys(t, m, "t") // closes the tree: the reader has the whole width
			screen := m.Render()
			if got := strings.Contains(screen, "(09:05)"); got != tt.wantTime {
				t.Errorf("time in the label = %v, want %v:\n%s", got, tt.wantTime, screen)
			}
			if !strings.Contains(screen, label) {
				t.Errorf("the speaker went with the time:\n%s", screen)
			}
		})
	}
}
