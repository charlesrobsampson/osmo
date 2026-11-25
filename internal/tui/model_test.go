package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestStartsPaused(t *testing.T) {
	m, e, _ := newTest(t, "one two three")
	if m.Playing() {
		t.Error("playing at start")
	}
	if e.Pos() != 0 {
		t.Errorf("pos %d, want 0", e.Pos())
	}
	if cmd := m.Init(); cmd != nil {
		t.Error("Init started something")
	}
}

func TestPlayAdvancesWord(t *testing.T) {
	m, e, clk := newTest(t, "one two three")
	m, cmd := send(t, m, space)
	if !m.Playing() {
		t.Fatal("not playing after space")
	}
	msg := finish(t, cmd, clk, 1, time.Second)
	m, cmd = send(t, m, msg)
	if e.Pos() != 1 {
		t.Fatalf("pos %d, want 1", e.Pos())
	}
	if cmd == nil {
		t.Fatal("playing should wait for the next word")
	}
	msg = finish(t, cmd, clk, 2, time.Second)
	m, _ = send(t, m, msg)
	if e.Pos() != 2 {
		t.Fatalf("pos %d, want 2", e.Pos())
	}
	if !m.Playing() {
		t.Error("stopped before the end")
	}
}

func TestPauseKeepsPositionAndRemainder(t *testing.T) {
	m, e, clk := newTest(t, "one two three")
	m, cmd := send(t, m, space)
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	clk.WaitCreated(1)
	clk.Advance(400 * time.Millisecond)

	m, pcmd := send(t, m, space)
	if m.Playing() {
		t.Fatal("still playing after second space")
	}
	if pcmd != nil {
		t.Error("pause should not start work")
	}
	stale := <-ch // the cancelled wait reports back
	m, scmd := send(t, m, stale)
	if scmd != nil {
		t.Error("a stale message started more work")
	}
	if e.Pos() != 0 || m.Playing() {
		t.Fatalf("pos %d playing %v after pause, want 0 and false", e.Pos(), m.Playing())
	}

	// Resume: the first word still owes the 600ms not yet spent.
	m, cmd = send(t, m, space)
	ch2 := make(chan tea.Msg, 1)
	go func() { ch2 <- cmd() }()
	clk.WaitCreated(2)
	got := clk.Pending()
	if len(got) != 1 || got[0] != 600*time.Millisecond {
		t.Fatalf("pending timers %v, want [600ms]", got)
	}
	clk.Advance(600 * time.Millisecond)
	m, _ = send(t, m, <-ch2)
	if e.Pos() != 1 {
		t.Fatalf("pos %d, want 1", e.Pos())
	}
}

func TestStaleAdvanceIgnored(t *testing.T) {
	m, e, _ := newTest(t, "one two three")
	m, _ = send(t, m, advanceMsg{gen: m.gen, pos: 2}) // not playing: ignored
	if e.Pos() != 0 {
		t.Errorf("pos %d, want 0", e.Pos())
	}
	m, _ = send(t, m, space)
	m, cmd := send(t, m, advanceMsg{gen: m.gen - 1, pos: 2})
	if cmd != nil || !m.Playing() {
		t.Error("an old generation changed the model")
	}
}

func TestEndOfDocument(t *testing.T) {
	m, e, clk := newTest(t, "one two")
	m, cmd := send(t, m, space)
	timers := 1
	for i := 0; i < 2; i++ {
		msg := finish(t, cmd, clk, timers, 10*time.Second)
		m, cmd = send(t, m, msg)
		timers++
	}
	if e.Pos() != 2 {
		t.Fatalf("pos %d, want 2", e.Pos())
	}
	if m.Playing() {
		t.Error("still playing at the end")
	}
	if cmd != nil {
		t.Error("work started at the end")
	}
	if v := m.View(); !contains(v, "two") {
		t.Errorf("last word not shown at the end:\n%s", v)
	}
	// Play at the end does nothing.
	m, cmd = send(t, m, space)
	if m.Playing() || cmd != nil {
		t.Error("play at the end started")
	}
}

func TestEmptyDocument(t *testing.T) {
	m, _, _ := newTest(t, "")
	m, cmd := send(t, m, space)
	if m.Playing() || cmd != nil {
		t.Error("an empty document should not play")
	}
	_ = m.View() // must not panic
}

func TestQuit(t *testing.T) {
	for _, k := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune{'q'}},
		{Type: tea.KeyCtrlC},
	} {
		m, _, _ := newTest(t, "one two three")
		m, _ = send(t, m, space)
		_, cmd := send(t, m, k)
		if cmd == nil {
			t.Fatalf("%v: no command", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%v: not a quit", k)
		}
	}
}

func TestQuitStopsWaiting(t *testing.T) {
	m, _, clk := newTest(t, "one two three")
	m, cmd := send(t, m, space)
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	clk.WaitCreated(1)
	send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("the wait outlived quit")
	}
}

func TestResizeKeepsPosition(t *testing.T) {
	m, e, clk := newTest(t, "one two three four five")
	m, cmd := send(t, m, space)
	m, _ = send(t, m, finish(t, cmd, clk, 1, time.Second))
	want := e.Pos()
	for _, sz := range []tea.WindowSizeMsg{
		{Width: 120, Height: 40}, {Width: 10, Height: 3}, {Width: 1, Height: 1},
		{Width: 0, Height: 0}, {Width: 80, Height: 24},
	} {
		var cmd tea.Cmd
		m, cmd = send(t, m, sz)
		if cmd != nil {
			t.Errorf("%v: resize returned work", sz)
		}
		if e.Pos() != want {
			t.Fatalf("%v: pos %d, want %d", sz, e.Pos(), want)
		}
		if !m.Playing() {
			t.Fatalf("%v: resize stopped playback", sz)
		}
		_ = m.View()
	}
}
