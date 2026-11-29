package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTheTurnArrivesAndCloses(t *testing.T) {
	h, err := newHost(0, 200)
	if err != nil {
		t.Fatal(err)
	}
	var m tea.Model = h
	m, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	for range len(h.words) {
		m, _ = m.Update(tickMsg{})
	}
	screen := ansi.Strip(m.(host).r.Render())
	// Once the turn is closed the status is an ordinary one, with a time left.
	if want := len(h.words); !strings.Contains(screen, "left") || m.(host).sent != want {
		t.Fatalf("sent %d of %d words, screen\n%s", m.(host).sent, want, screen)
	}
}
