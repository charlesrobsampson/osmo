package reader

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func growingHost(t *testing.T, clk fakeClock) *host {
	t.Helper()
	r, err := NewGrowing(Options{ID: "g", Clock: clk, WPM: 60})
	if err != nil {
		t.Fatal(err)
	}
	r.SetSize(40, 10)
	r.Focus()
	return newHost(t, r)
}

// readUntil lets the clock run, a timer at a time, until the screen shows want.
func readUntil(t *testing.T, h *host, clk fakeClock, want string) {
	t.Helper()
	for range 40 {
		if strings.Contains(ansi.Strip(h.r.Render()), want) {
			return
		}
		if len(clk.Pending()) > 0 {
			clk.Advance(5 * time.Second)
		}
		h.settle()
	}
	t.Fatalf("the screen never showed %q:\n%s", want, h.r.Render())
}

func TestGrowingReaderWaitsAtTheEndAndGoesOn(t *testing.T) {
	clk := newClock()
	h := growingHost(t, clk)
	h.send(AppendMsg{ID: "g", Text: "one two "})
	h.press(" ")
	readUntil(t, h, clk, "...")
	if h.r.Pos() != 1 {
		t.Fatalf("position %d while waiting, want the last word, 1", h.r.Pos())
	}

	h.send(AppendMsg{ID: "g", Text: "three four "})
	readUntil(t, h, clk, "four")
	if strings.Count(h.r.Render(), "...") != 0 && h.r.Pos() < 3 {
		t.Fatalf("marker shown at position %d with words ahead", h.r.Pos())
	}
	readUntil(t, h, clk, "...")
	if h.r.Pos() != 3 {
		t.Fatalf("position %d after all words, want 3", h.r.Pos())
	}
}

func TestGrowingReaderIgnoresOtherIDs(t *testing.T) {
	clk := newClock()
	h := growingHost(t, clk)
	h.send(AppendMsg{ID: "other", Text: "one two "})
	h.send(CloseMsg{ID: "other"})
	if got := ansi.Strip(h.r.Render()); strings.Contains(got, "2 words") {
		t.Fatalf("words of another reader arrived:\n%s", got)
	}
	h.send(AppendMsg{ID: "g", Text: "one two "})
	if got := ansi.Strip(h.r.Render()); !strings.Contains(got, "2 words") {
		t.Fatalf("its own words did not arrive:\n%s", got)
	}
}

func TestClosingTheTurnEndsTheReaderWithoutQuitting(t *testing.T) {
	clk := newClock()
	h := growingHost(t, clk)
	h.send(AppendMsg{ID: "g", Text: "one two "})
	h.press(" ")
	readUntil(t, h, clk, "...")
	h.send(CloseMsg{ID: "g"})
	for range 10 {
		if len(clk.Pending()) > 0 {
			clk.Advance(5 * time.Second)
		}
		h.settle()
	}
	if h.r.in.Playing() || strings.Contains(h.r.Render(), "...") {
		t.Fatalf("still playing or waiting after Close:\n%s", h.r.Render())
	}
	if h.r.Pos() != 2 {
		t.Fatalf("position %d, want the end, 2", h.r.Pos())
	}
	if h.quits != 0 || len(h.got(DoneMsg{})) != 0 {
		t.Fatal("closing the turn quit or sent DoneMsg: that is the host's call")
	}
	h.send(AppendMsg{ID: "g", Text: "late "})
	if h.r.doc.WordCount() != 2 {
		t.Fatal("words came after Close")
	}
}

func TestSectionsOfAGrowingReader(t *testing.T) {
	clk := newClock()
	h := growingHost(t, clk)
	h.send(AppendMsg{ID: "g", Text: "one two "})
	h.send(SectionMsg{ID: "g", Title: "Next"})
	h.send(AppendMsg{ID: "g", Text: "three "})
	h.r.Seek(2)
	if hd, ok := h.r.Heading(); !ok || hd.Title != "Next" {
		t.Fatalf("Heading() = %+v %v, want Next", hd, ok)
	}
}

func TestOtherReadersTakeNoWords(t *testing.T) {
	r := sized(t, Options{ID: "g"}, "one two")
	if cmd := r.Append("three"); cmd != nil || r.doc.WordCount() != 2 {
		t.Fatal("a reader that is not growing took words")
	}
}

func TestFeedingFromCommandsWhileReading(t *testing.T) {
	clk := newClock()
	h := growingHost(t, clk)
	h.press(" ")
	for i := range 20 {
		h.run(func() tea.Msg { return AppendMsg{ID: "g", Text: "word" + string(rune('a'+i)) + " "} })
	}
	h.run(func() tea.Msg { return CloseMsg{ID: "g"} })
	for range 80 {
		if len(clk.Pending()) > 0 {
			clk.Advance(5 * time.Second)
		}
		h.settle()
	}
	if h.r.in.Playing() && h.r.doc.Open() {
		t.Fatalf("still open and playing; position %d", h.r.Pos())
	}
	if h.r.Pos() > h.r.doc.WordCount() {
		t.Fatalf("position %d past the %d words", h.r.Pos(), h.r.doc.WordCount())
	}
}

func TestGrowingLogHasCountsNotText(t *testing.T) {
	var out strings.Builder
	log := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	r, err := NewGrowing(Options{ID: "g", Log: log})
	if err != nil {
		t.Fatal(err)
	}
	r.Append("secret words here ")
	got := out.String()
	if !strings.Contains(got, "words=3") || !strings.Contains(got, "open=true") || strings.Contains(got, "secret") {
		t.Fatalf("log line %q: want counts and no text", got)
	}
}
