package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// newTest builds a model over text with a fake clock at 60 wpm (one second a
// word before pauses), sized 40x9.
func newTest(t *testing.T, text string) (Model, *timing.Engine, *timing.FakeClock) {
	t.Helper()
	d, err := doc.ParseText(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return newTestDoc(t, d)
}

func newTestMD(t *testing.T, text string) (Model, *timing.Engine, *timing.FakeClock) {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return newTestDoc(t, d)
}

func newTestDoc(t *testing.T, d *doc.Document) (Model, *timing.Engine, *timing.FakeClock) {
	t.Helper()
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	e := timing.New(d, cfg, clk)
	m := New(d, e, Options{})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 9})
	return next.(Model), e, clk
}

var space = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}

func send(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

// finish runs cmd (a wait for the next word) in the background, lets the fake
// clock advance by d once the timer exists, and returns the message.
func finish(t *testing.T, cmd tea.Cmd, clk *timing.FakeClock, timers int, d time.Duration) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command")
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	clk.WaitCreated(timers)
	clk.Advance(d)
	select {
	case msg := <-ch:
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("command did not return")
		return nil
	}
}

func resize(t *testing.T, m Model, w, h int) Model {
	t.Helper()
	m, _ = send(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	return m
}
