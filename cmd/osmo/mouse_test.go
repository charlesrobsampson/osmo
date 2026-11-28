package main

import (
	"bytes"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestMouseSettings(t *testing.T) {
	tests := []struct {
		name          string
		vars          map[string]string
		reports, play bool
	}{
		{"default: reports, click does not play", map[string]string{"TERM": "xterm"}, true, false},
		{"click to play on", map[string]string{"TERM": "xterm", "OSMO_CLICK_PLAY": "1"}, true, true},
		{"click to play needs exactly 1", map[string]string{"TERM": "xterm", "OSMO_CLICK_PLAY": "yes"}, true, false},
		{"mouse off", map[string]string{"TERM": "xterm", "OSMO_MOUSE": "0"}, false, false},
		{"no TERM is the plain path", map[string]string{}, false, false},
		{"dumb terminal", map[string]string{"TERM": "dumb"}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(tt.vars, true)
			runWith([]string{write(t, "a.md", "some words here\n")}, &bytes.Buffer{}, &bytes.Buffer{}, f.env)
			m, _ := f.started.Update(tea.WindowSizeMsg{Width: 60, Height: 9})
			if got := m.View().MouseMode == tea.MouseModeCellMotion; got != tt.reports {
				t.Errorf("reports = %v, want %v", got, tt.reports)
			}
			if !strings.Contains(ansi.Strip(m.View().Content), "some") {
				t.Fatalf("not on the first word:\n%s", m.View().Content)
			}
			m, cmd := m.Update(tea.MouseClickMsg{X: 30, Y: 4, Button: tea.MouseLeft})
			// A playing reader moves to the next word when its timer fires.
			if cmd != nil {
				msg := cmd()
				if batch, ok := msg.(tea.BatchMsg); ok {
					for _, c := range batch {
						if c != nil {
							msg = c()
							break
						}
					}
				}
				m, _ = m.Update(msg)
			}
			if got := strings.Contains(ansi.Strip(m.View().Content), "words"); got != tt.play {
				t.Errorf("playing after click = %v, want %v", got, tt.play)
			}
		})
	}
}
