package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// newTest builds a model over text with a fake clock at 60 wpm (one second a
// word before pauses), sized 40x10.
func newTest(t testing.TB, text string) (Model, *timing.Engine, *timing.FakeClock) {
	t.Helper()
	d, err := doc.ParseText(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return newTestDoc(t, d)
}

func newTestMD(t testing.TB, text string) (Model, *timing.Engine, *timing.FakeClock) {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return newTestDoc(t, d)
}

func newTestDoc(t testing.TB, d *doc.Document) (Model, *timing.Engine, *timing.FakeClock) {
	t.Helper()
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	e := timing.New(d, cfg, clk)
	m := New(d, e, Options{Clock: clk})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	return next.(Model), e, clk
}

var space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}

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

func press(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

func repeat(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r), IsRepeat: true}
}

func release(r rune) tea.KeyReleaseMsg { return tea.KeyReleaseMsg{Code: r} }

// eventTypes is what a terminal with the kitty keyboard protocol answers: the
// "report event types" flag, bit 1 of the protocol flags.
var eventTypes = tea.KeyboardEnhancementsMsg{Flags: 1 | 2}

// typeKeys sends each rune as a key press and returns the last command.
func typeKeys(t *testing.T, m Model, keys string) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, r := range keys {
		m, cmd = send(t, m, press(r))
	}
	return m, cmd
}

// bKey is the key that opens the block the reader is at.
var bKey = tea.KeyPressMsg{Code: 'b', Text: "b"}
