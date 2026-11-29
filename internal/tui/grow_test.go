package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func newGrowing(t *testing.T, mode string, color bool, text string) (Model, *doc.Growing, *timing.FakeClock) {
	t.Helper()
	g := &doc.Growing{}
	g.Append(text)
	d := g.Snapshot()
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	m := New(d, timing.New(d, cfg, clk), Options{Clock: clk, Mode: mode, Color: color})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	return m, g, clk
}

// readTo plays m until it has shown word pos and waits for the next, one timer
// at a time. timers is how many the clock has made so far.
func readTo(t *testing.T, m Model, clk *timing.FakeClock, timers *int, pos int) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	if !m.Playing() {
		m, cmd = send(t, m, space)
	}
	for m.engine.Pos() < pos {
		*timers++
		m, cmd = send(t, m, finish(t, cmd, clk, *timers, 10*time.Second))
	}
	return m, cmd
}

func TestWaitMarkShowsAtTheEndOfAnOpenDocumentInEveryMode(t *testing.T) {
	for _, mode := range []string{"pivot", "ticker", "scroll", "page"} {
		for _, color := range []bool{false, true} {
			name := mode + " plain"
			glyph := "..."
			if color {
				name, glyph = mode+" color", "…"
			}
			t.Run(name, func(t *testing.T) {
				m, _, clk := newGrowing(t, mode, color, "one two ")
				if strings.Contains(m.Render(), glyph) {
					t.Fatal("marker shown before reading")
				}
				timers := 0
				m, cmd := readTo(t, m, clk, &timers, 1)
				timers++
				m, _ = send(t, m, finish(t, cmd, clk, timers, 10*time.Second))
				if got := ansi.Strip(m.Render()); !strings.Contains(got, glyph) || !strings.Contains(got, "two") {
					t.Fatalf("at the head the screen is\n%s\nwant the word and %q", got, glyph)
				}
				if m.engine.Pos() != 1 {
					t.Fatalf("position %d, want to stay on the last word, 1", m.engine.Pos())
				}
			})
		}
	}
}

func TestWaitMarkClearsAndReadingGoesOnAtPace(t *testing.T) {
	m, g, clk := newGrowing(t, "pivot", false, "one two ")
	timers := 0
	m, cmd := readTo(t, m, clk, &timers, 1)
	timers++
	m, _ = send(t, m, finish(t, cmd, clk, timers, 10*time.Second))
	if !strings.Contains(m.Render(), "...") {
		t.Fatal("no marker while waiting")
	}

	g.Append("three four ")
	m, cmd = send(t, m, GrowMsg{g.Snapshot()})
	timers++
	m, cmd = send(t, m, finish(t, cmd, clk, timers, 0)) // already waited: the next word at once
	if m.engine.Pos() != 2 || strings.Contains(m.Render(), "...") || !strings.Contains(m.Render(), "three") {
		t.Fatalf("pos %d after words came, screen\n%s", m.engine.Pos(), m.Render())
	}
	// "three" is shown for its own second, not less.
	timers++
	go cmd()
	clk.WaitCreated(timers)
	if got := clk.Pending(); len(got) != 1 || got[0] != time.Second {
		t.Fatalf("pending %v, want [1s]", got)
	}
}

func TestWordsFasterThanThePaceAreAllShownInOrder(t *testing.T) {
	m, g, clk := newGrowing(t, "pivot", false, "w0 ")
	var cmd tea.Cmd
	m, cmd = send(t, m, space)
	for i := 1; i <= 6; i++ {
		g.Append("w" + string(rune('0'+i)) + " ")
		m, _ = send(t, m, GrowMsg{g.Snapshot()})
	}
	for want := 1; want <= 6; want++ {
		m, cmd = send(t, m, finish(t, cmd, clk, want, 10*time.Second))
		if got := m.engine.Pos(); got != want {
			t.Fatalf("after %d steps position %d: a word was skipped or repeated", want, got)
		}
		if strings.Contains(m.Render(), "...") && want < 6 {
			t.Fatalf("marker shown at word %d while later words exist", want)
		}
	}
}

func TestBottomKeyJumpsToTheHeadOfAnOpenDocument(t *testing.T) {
	m, g, _ := newGrowing(t, "pivot", false, "a b ")
	g.Append("c d e ")
	m, _ = send(t, m, GrowMsg{g.Snapshot()})
	m, _ = send(t, m, press('G'))
	if m.engine.Pos() != 4 {
		t.Fatalf("position %d, want the last word that exists, 4", m.engine.Pos())
	}
}

func TestClosingTheDocumentEndsTheWait(t *testing.T) {
	m, g, clk := newGrowing(t, "pivot", false, "one two ")
	timers := 0
	m, cmd := readTo(t, m, clk, &timers, 1)
	timers++
	m, _ = send(t, m, finish(t, cmd, clk, timers, 10*time.Second))
	g.Close()
	m, cmd = send(t, m, GrowMsg{g.Snapshot()})
	timers++
	m, _ = send(t, m, finish(t, cmd, clk, timers, 0))
	if m.Playing() || strings.Contains(m.Render(), "...") || m.doc.Open() {
		t.Fatalf("playing %v open %v after close, screen\n%s", m.Playing(), m.doc.Open(), m.Render())
	}
	if m.engine.Pos() != 2 {
		t.Fatalf("position %d, want the end, 2", m.engine.Pos())
	}
}

func TestJumpBackWhileWaitingKeepsReading(t *testing.T) {
	m, _, clk := newGrowing(t, "pivot", false, "one two ")
	timers := 0
	m, cmd := readTo(t, m, clk, &timers, 1)
	timers++
	m, _ = send(t, m, finish(t, cmd, clk, timers, 10*time.Second))
	m, cmd = send(t, m, press('g'))
	m, cmd = send(t, m, press('g'))
	if m.engine.Pos() != 0 || cmd == nil || strings.Contains(m.Render(), "...") {
		t.Fatalf("pos %d, cmd %v: reading did not go on from the top", m.engine.Pos(), cmd != nil)
	}
}

func TestOpenDocumentStatusHasNoPercentage(t *testing.T) {
	m, _, _ := newGrowing(t, "pivot", false, "one two ")
	if got := m.Render(); strings.Contains(got, "%") || !strings.Contains(got, "2 words") {
		t.Fatalf("status of an open document\n%s", got)
	}
}

func TestPlayingAnEmptyOpenDocumentWaits(t *testing.T) {
	m, g, clk := newGrowing(t, "pivot", false, "")
	m, cmd := send(t, m, space)
	m, _ = send(t, m, finish(t, cmd, clk, 0, 0))
	if !m.Playing() || !strings.Contains(m.Render(), "...") {
		t.Fatalf("playing %v, screen\n%s", m.Playing(), m.Render())
	}
	g.Append("hello ")
	m, cmd = send(t, m, GrowMsg{g.Snapshot()})
	m, _ = send(t, m, finish(t, cmd, clk, 1, time.Second)) // "hello" gets its own second
	if m.engine.Pos() != 0 || !strings.Contains(m.Render(), "hello") || !strings.Contains(m.Render(), "...") {
		t.Fatalf("pos %d, screen\n%s", m.engine.Pos(), m.Render())
	}
}
