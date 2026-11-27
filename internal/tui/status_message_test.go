package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

// messageStates are the ways the message row gets text, each from a model at rest.
var messageStates = []struct {
	name string
	do   func(t *testing.T, m Model) Model
	want string
}{
	{"toast", func(t *testing.T, m Model) Model { m, _ = send(t, m, press('L')); return m }, "long"},
	{"error", func(t *testing.T, m Model) Model {
		m = typeLine(t, m, "set nosuch=1")
		m, _ = send(t, m, enter)
		return m
	}, "unknown setting"},
	{"prompt", func(t *testing.T, m Model) Model { return typeLine(t, m, "se") }, ":se_"},
}

func messageModel(t *testing.T, w, h int, color bool) Model {
	t.Helper()
	m, _ := cmdModel(t, Options{Color: color})
	return resize(t, m, w, h)
}

func TestMessageRowIsBlankAtRest(t *testing.T) {
	for _, color := range []bool{false, true} {
		m := messageModel(t, 60, 12, color)
		lines := screenLines(m)
		if last := lines[len(lines)-1]; strings.TrimSpace(last) != "" {
			t.Errorf("color=%v: message row at rest is %q", color, last)
		}
		if !strings.Contains(lines[len(lines)-2], "wpm") {
			t.Errorf("color=%v: progress row is not above the message row: %q", color, lines[len(lines)-2])
		}
	}
}

func TestMessagesShowOnTheLastRow(t *testing.T) {
	for _, s := range messageStates {
		for _, color := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s color=%v", s.name, color), func(t *testing.T) {
				m := s.do(t, messageModel(t, 60, 12, color))
				lines := screenLines(m)
				if last := lines[len(lines)-1]; !strings.Contains(last, s.want) {
					t.Errorf("last row %q does not show %q", last, s.want)
				}
				if !strings.Contains(lines[len(lines)-2], "wpm") {
					t.Errorf("a message replaced the progress row: %q", lines[len(lines)-2])
				}
			})
		}
	}
}

func TestMessageNeverMovesTheRowsAbove(t *testing.T) {
	for _, p := range layout.Presets() {
		for h := messageRowMinHeight; h <= 30; h++ {
			rest := toPreset(t, messageModel(t, 60, h, false), p.Name)
			for _, s := range messageStates {
				lines, was := screenLines(s.do(t, rest)), screenLines(rest)
				if got, want := strings.Join(lines[:h-1], "\n"), strings.Join(was[:h-1], "\n"); got != want {
					t.Errorf("%s h=%d %s: rows above the message moved:\n%s\nwas\n%s", p.Name, h, s.name, got, want)
				}
			}
		}
	}
}

func TestMessageNeverOverflows(t *testing.T) {
	for h := 1; h <= 30; h++ {
		for _, w := range []int{1, 5, 12, 40, 80} {
			for _, s := range messageStates {
				m := s.do(t, messageModel(t, 60, 12, false))
				m = resize(t, m, w, h)
				lines := screenLines(m)
				if len(lines) != h {
					t.Fatalf("%s %dx%d: %d lines", s.name, w, h, len(lines))
				}
				for _, l := range lines {
					if lipgloss.Width(l) > w {
						t.Errorf("%s %dx%d: line %q wider than the screen", s.name, w, h, l)
					}
				}
			}
		}
	}
}

func TestShortScreenMessageReplacesProgress(t *testing.T) {
	m := messageModel(t, 60, 5, false)
	m, _ = send(t, m, press('r'))
	lines := screenLines(m)
	if !strings.Contains(lines[len(lines)-1], "ticker") {
		t.Errorf("no room for a third row, the message should take the last row: %v", lines)
	}
}

// statusLines splits the bottom of the screen into the three status rows. A row
// the screen has no room for is empty.
func statusLines(m Model) (section, progress, message string) {
	lines := screenLines(m)
	tail := lines[len(lines)-m.statusRows():]
	switch len(tail) {
	case 3:
		return tail[0], tail[1], tail[2]
	case 2:
		return tail[0], tail[1], ""
	}
	return "", tail[0], ""
}

func progressLine(m Model) string {
	_, progress, _ := statusLines(m)
	return progress
}

// lastRow is the bottom row of the screen: the message row where there is one.
func lastRow(m Model) string {
	lines := screenLines(m)
	return lines[len(lines)-1]
}

func TestModeToastIsOnTheMessageRow(t *testing.T) {
	m, _ := send(t, messageModel(t, 60, 12, false), press('r'))
	if _, progress, message := statusLines(m); !strings.Contains(message, "ticker") || !strings.Contains(progress, "wpm") {
		t.Errorf("progress %q, message %q", progress, message)
	}
}

func TestMessageRowGolden(t *testing.T) {
	var b strings.Builder
	for _, color := range []bool{false, true} {
		for _, s := range append([]struct {
			name string
			do   func(t *testing.T, m Model) Model
			want string
		}{{"rest", func(_ *testing.T, m Model) Model { return m }, ""}}, messageStates...) {
			m := s.do(t, messageModel(t, 40, 8, color))
			fmt.Fprintf(&b, "%s color=%v\n%s\n\n", s.name, color, m.Render())
		}
	}
	golden(t, "testdata/message_row.golden", b.String())
}
