package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

const eightWords = "a b c d e f g h"

func TestQuitKeys(t *testing.T) {
	for _, msg := range []tea.KeyPressMsg{press('q'), {Code: 'c', Mod: tea.ModCtrl}} {
		m, _, _ := newTest(t, eightWords)
		_, cmd := send(t, m, msg)
		if cmd == nil {
			t.Fatalf("%v: no command", msg)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%v: did not quit", msg)
		}
	}
}

func TestSpeedKeys(t *testing.T) {
	m, e, _ := newTest(t, eightWords) // 60 wpm
	m, _ = typeKeys(t, m, "f")
	if got := e.Config().WPM; got != 85 {
		t.Errorf("after f: %d wpm, want 85", got)
	}
	m, _ = typeKeys(t, m, "ss")
	if got := e.Config().WPM; got != 35 {
		t.Errorf("after ss: %d wpm, want 35", got)
	}
	m, _ = typeKeys(t, m, "ssss")
	if got := e.Config().WPM; got != 1 {
		t.Errorf("clamped: %d wpm, want 1", got)
	}
	_ = m
}

func TestTopAndBottom(t *testing.T) {
	m, e, _ := newTest(t, eightWords)
	m, _ = typeKeys(t, m, "G")
	if e.Pos() != 7 {
		t.Errorf("G: pos %d, want 7", e.Pos())
	}
	m, _ = typeKeys(t, m, "g")
	if e.Pos() != 7 {
		t.Errorf("one g moved to %d", e.Pos())
	}
	m, _ = typeKeys(t, m, "g")
	if e.Pos() != 0 {
		t.Errorf("gg: pos %d, want 0", e.Pos())
	}
	// g, then another key, then g: not a gg
	e.Seek(5)
	m, _ = typeKeys(t, m, "gxg")
	if e.Pos() != 5 {
		t.Errorf("gxg moved to %d", e.Pos())
	}
	_ = m
}

const sentences = "One two three. Four five six seven. Eight nine."

// words: One0 two1 three.2 | Four3 five4 six5 seven.6 | Eight7 nine.8

func TestSentenceKeys(t *testing.T) {
	cases := []struct {
		start int
		keys  string
		want  int
	}{
		{5, "h", 3},  // mid-sentence: its start
		{3, "h", 0},  // at a start: the previous start
		{0, "h", 0},  // first sentence: stays
		{8, "h", 7},  // last word
		{1, "l", 3},  // next sentence start
		{4, "l", 7},  // next sentence start
		{7, "l", 8},  // last sentence: the last word
		{8, "l", 8},  // already there
		{5, "hh", 0}, // twice
	}
	for _, c := range cases {
		m, e, _ := newTest(t, sentences)
		e.Seek(c.start)
		typeKeys(t, m, c.keys)
		if e.Pos() != c.want {
			t.Errorf("pos %d, keys %q: got %d, want %d", c.start, c.keys, e.Pos(), c.want)
		}
	}
}

func TestSentenceKeysEmptyDoc(t *testing.T) {
	m, e, _ := newTest(t, "")
	typeKeys(t, m, "hlGgg")
	if e.Pos() != 0 {
		t.Errorf("pos %d on empty text", e.Pos())
	}
}

func TestSeekWhilePlayingKeepsPlaying(t *testing.T) {
	m, e, clk := newTest(t, sentences)
	m, cmd := send(t, m, space)
	m, _ = send(t, m, press('l'))
	if !m.Playing() || e.Pos() != 3 {
		t.Fatalf("playing %v pos %d, want playing at 3", m.Playing(), e.Pos())
	}
	msg := finish(t, cmd, clk, 1, time.Second)
	m, _ = send(t, m, msg)
	if e.Pos() != 4 {
		t.Errorf("pos %d, want 4", e.Pos())
	}
}

// tick runs the pending tick command: it waits for its timer (the timers-th
// one the fake clock has seen), advances the clock by d and delivers the result.
func tick(t *testing.T, m Model, cmd tea.Cmd, clk *timing.FakeClock, timers int, d time.Duration) (Model, tea.Cmd) {
	t.Helper()
	return send(t, m, finish(t, cmd, clk, timers, d))
}

// tickHeld is tick for a key that is being held: the terminal's repeat event
// arrives before the loop wakes.
func tickHeld(t *testing.T, m Model, cmd tea.Cmd, clk *timing.FakeClock, timers int, d time.Duration, key rune) (Model, tea.Cmd) {
	t.Helper()
	msg := finish(t, cmd, clk, timers, d)
	m, _ = send(t, m, repeat(key))
	return send(t, m, msg)
}

func TestNativeHoldForward(t *testing.T) {
	m, e, clk := newTest(t, eightWords)
	m, _ = send(t, m, eventTypes)
	m, cmd := send(t, m, press('j'))
	if e.Pos() != 1 {
		t.Fatalf("press: pos %d, want 1", e.Pos())
	}
	m, cmd = tickHeld(t, m, cmd, clk, 1, time.Second, 'j')
	if e.Pos() != 2 {
		t.Fatalf("after one second: pos %d, want 2", e.Pos())
	}
	m, cmd = tickHeld(t, m, cmd, clk, 2, time.Second, 'j')
	if e.Pos() != 3 {
		t.Fatalf("after two seconds: pos %d, want 3", e.Pos())
	}
	m, _ = send(t, m, repeat('j')) // repeats change nothing
	m, _ = send(t, m, release('j'))
	if e.Pos() != 3 || m.Playing() {
		t.Fatalf("after release: pos %d playing %v", e.Pos(), m.Playing())
	}
	// the wait still pending ends without moving anything
	m, _ = tick(t, m, cmd, clk, 3, 5*time.Second)
	if e.Pos() != 3 {
		t.Errorf("stale tick moved to %d", e.Pos())
	}
}

func TestNativeHoldBackAndStopsAtStart(t *testing.T) {
	m, e, clk := newTest(t, eightWords)
	e.Seek(2)
	m, _ = send(t, m, eventTypes)
	m, cmd := send(t, m, press('k'))
	if e.Pos() != 1 {
		t.Fatalf("press: pos %d, want 1", e.Pos())
	}
	m, cmd = tickHeld(t, m, cmd, clk, 1, time.Second, 'k')
	if e.Pos() != 0 {
		t.Fatalf("pos %d, want 0", e.Pos())
	}
	m, cmd = tickHeld(t, m, cmd, clk, 2, time.Second, 'k')
	if e.Pos() != 0 || cmd != nil {
		t.Errorf("at the start: pos %d, cmd %v; want 0 and no more ticks", e.Pos(), cmd != nil)
	}
	_ = m
}

func TestHoldForwardStopsAtLastWord(t *testing.T) {
	m, e, clk := newTest(t, "a b c")
	e.Seek(1)
	m, _ = send(t, m, eventTypes)
	m, cmd := send(t, m, press('j'))
	m, cmd = tickHeld(t, m, cmd, clk, 1, 5*time.Second, 'j')
	if e.Pos() != 2 || cmd != nil {
		t.Errorf("pos %d, cmd %v; want 2 and no more ticks", e.Pos(), cmd != nil)
	}
	_ = m
}

func TestTapWhilePausedStepsOneWord(t *testing.T) {
	m, e, _ := newTest(t, eightWords)
	m, _ = send(t, m, eventTypes)
	m, _ = send(t, m, press('j'))
	m, _ = send(t, m, release('j'))
	if e.Pos() != 1 {
		t.Errorf("tap j: pos %d, want 1", e.Pos())
	}
	m, _ = send(t, m, press('k'))
	m, _ = send(t, m, release('k'))
	if e.Pos() != 0 {
		t.Errorf("tap k: pos %d, want 0", e.Pos())
	}
}

func TestHoldPausesPlayback(t *testing.T) {
	m, e, _ := newTest(t, eightWords)
	m, _ = send(t, m, eventTypes)
	m, _ = send(t, m, space)
	m, _ = send(t, m, press('j'))
	if m.Playing() {
		t.Error("still playing during a hold")
	}
	m, _ = send(t, m, release('j'))
	if m.Playing() || e.Pos() != 1 {
		t.Errorf("playing %v pos %d after release", m.Playing(), e.Pos())
	}
}

func TestHoldDirectionChange(t *testing.T) {
	m, e, clk := newTest(t, eightWords)
	e.Seek(4)
	m, _ = send(t, m, eventTypes)
	m, _ = send(t, m, press('j'))
	m, cmd := send(t, m, press('k')) // takes over at once
	if e.Pos() != 4 {
		t.Fatalf("pos %d, want 4 (one forward, one back)", e.Pos())
	}
	m, _ = send(t, m, release('j')) // late release of the old key: ignored
	m, _ = tick(t, m, cmd, clk, 1, time.Second)
	if e.Pos() != 3 {
		t.Errorf("still reading back: pos %d, want 3", e.Pos())
	}
}

func TestQuitDuringHold(t *testing.T) {
	m, _, _ := newTest(t, eightWords)
	m, _ = send(t, m, eventTypes)
	m, _ = send(t, m, press('j'))
	_, cmd := send(t, m, press('q'))
	if cmd == nil {
		t.Fatal("no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q did not quit during a hold")
	}
}

func TestHeuristicHold(t *testing.T) {
	m, e, clk := newTest(t, eightWords) // no enhancements message: plain terminal
	m, cmd := send(t, m, press('j'))
	if e.Pos() != 1 || cmd != nil {
		t.Fatalf("first byte: pos %d, cmd %v; want 1 and no ticks yet", e.Pos(), cmd != nil)
	}
	clk.Advance(400 * time.Millisecond) // the OS repeat delay
	m, cmd = send(t, m, press('j'))     // first repeat: the hold begins
	if cmd == nil {
		t.Fatal("hold did not start ticking")
	}
	// bytes keep arriving every 20ms for a second
	for i := 1; i <= 50; i++ {
		msg := finish(t, cmd, clk, i, 20*time.Millisecond)
		m, _ = send(t, m, press('j'))
		m, cmd = send(t, m, msg)
	}
	if e.Pos() != 2 {
		t.Fatalf("after a second of repeats: pos %d, want 2", e.Pos())
	}
	// the bytes stop: the hold ends within the timeout and the loop with it
	for i := 51; cmd != nil && i < 100; i++ {
		msg := finish(t, cmd, clk, i, 20*time.Millisecond)
		m, cmd = send(t, m, msg)
	}
	if cmd != nil {
		t.Fatal("hold never ended")
	}
	if e.Pos() != 2 {
		t.Errorf("pos %d after the hold ended, want 2", e.Pos())
	}
}

func TestHoldKeyFollowsKeymap(t *testing.T) {
	// the hold keys come from the keymap, not from the detector's defaults
	m, e, _ := newTest(t, eightWords)
	km := m.keymap
	delete(km, "j")
	km["x"] = "hold_forward"
	m = m.WithKeymap(km)
	m, _ = send(t, m, eventTypes)
	m, _ = send(t, m, press('j'))
	if e.Pos() != 0 {
		t.Errorf("unbound j moved to %d", e.Pos())
	}
	m, _ = send(t, m, press('x'))
	if e.Pos() != 1 {
		t.Errorf("rebound x: pos %d, want 1", e.Pos())
	}
}

func TestStaleHoldTickIgnored(t *testing.T) {
	m, e, clk := newTest(t, eightWords)
	e.Seek(4)
	m, _ = send(t, m, eventTypes)
	m, old := send(t, m, press('j')) // 5, with a tick pending
	m, _ = send(t, m, release('j'))
	m, _ = send(t, m, press('k')) // 4, a new hold with its own tick
	if e.Pos() != 4 {
		t.Fatalf("pos %d, want 4", e.Pos())
	}
	// the first hold's tick arrives while the second hold is reading
	m, cmd := tick(t, m, old, clk, 1, time.Second)
	if e.Pos() != 4 {
		t.Errorf("stale tick moved to %d, want 4", e.Pos())
	}
	if cmd != nil {
		t.Error("stale tick scheduled a second loop")
	}
	_ = m
}

func TestModifiedHoldKeysAreNotHolds(t *testing.T) {
	for _, mod := range []tea.KeyMod{tea.ModCtrl, tea.ModAlt} {
		m, e, _ := newTest(t, eightWords)
		e.Seek(3)
		m, _ = send(t, m, eventTypes)
		m, cmd := send(t, m, tea.KeyPressMsg{Code: 'j', Mod: mod})
		m, _ = send(t, m, tea.KeyPressMsg{Code: 'k', Mod: mod})
		if e.Pos() != 3 || cmd != nil {
			t.Errorf("mod %v: pos %d, cmd %v; want 3 and none", mod, e.Pos(), cmd != nil)
		}
	}
}

func TestModifiedKeyReachesKeymap(t *testing.T) {
	// ctrl+j is not the hold key j: the keymap may bind it
	m, e, _ := newTest(t, eightWords)
	km := m.keymap
	km["ctrl+j"] = "faster"
	m = m.WithKeymap(km)
	m, _ = send(t, m, tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	if got := e.Config().WPM; got != 85 || e.Pos() != 0 {
		t.Errorf("wpm %d pos %d, want 85 and 0", got, e.Pos())
	}
}
