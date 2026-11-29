package reader

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"
)

func TestScriptedSession(t *testing.T) {
	clk := newClock()
	store := &memStore{}
	r := sized(t, Options{ID: "a", Clock: clk, Store: store, Key: "guide", WPM: 60}, guide)
	h := newHost(t, r)

	t.Run("keys do nothing until focus", func(t *testing.T) {
		h.press(" ")
		if h.r.in.Playing() {
			t.Fatal("played without focus")
		}
	})
	t.Run("a window size is not the pane's size", func(t *testing.T) {
		h.send(tea.WindowSizeMsg{Width: 200, Height: 50})
		if got := strings.Count(h.r.Render(), "\n") + 1; got != 10 {
			t.Fatalf("%d lines after the host's resize, want the pane's 10", got)
		}
	})
	t.Run("play moves into the next section and says so", func(t *testing.T) {
		h.r.Focus()
		h.press(" ")
		if !h.r.in.Playing() {
			t.Fatal("not playing after space with focus")
		}
		for h.r.Pos() < 4 {
			waitTimer(t, clk)
			clk.Advance(5 * time.Second)
			h.settle()
		}
		if msgs := h.got(HeadingMsg{}); len(msgs) == 0 {
			t.Fatal("no HeadingMsg after crossing a heading")
		} else if last := msgs[len(msgs)-1].(HeadingMsg); last.ID != "a" || last.Heading.Title != "Two" {
			t.Errorf("last heading message %+v, want Two from reader a", last)
		}
		if h, ok := h.r.Heading(); !ok || h.Title != "Two" || h.Level != 2 || h.Parent != 0 {
			t.Errorf("Heading() = %+v %v, want Two level 2 under heading 0", h, ok)
		}
	})
	t.Run("pause reports and saves the position", func(t *testing.T) {
		h.press(" ")
		msgs := h.got(PositionMsg{})
		if len(msgs) == 0 {
			t.Fatal("no PositionMsg on pause")
		}
		last := msgs[len(msgs)-1].(PositionMsg)
		if last.Pos != h.r.Pos() || store.saved["guide"].Pos != last.Pos {
			t.Errorf("message %+v, store %+v, reader at %d: all should agree", last, store.saved["guide"], h.r.Pos())
		}
	})
	t.Run("blur pauses and reports", func(t *testing.T) {
		h.r.Focus()
		h.press(" ")
		waitTimer(t, clk)
		clk.Advance(5 * time.Second)
		h.settle()
		before := len(h.got(PositionMsg{}))
		h.run(h.r.Blur())
		h.settle()
		if h.r.in.Playing() || h.r.Focused() {
			t.Error("still playing or focused after Blur")
		}
		if len(h.got(PositionMsg{})) <= before {
			t.Error("Blur did not report the position")
		}
	})
	t.Run("restore from the store", func(t *testing.T) {
		again := sized(t, Options{Store: store, Key: "guide"}, guide)
		if again.Pos() != h.r.Pos() {
			t.Errorf("restored at %d, want %d", again.Pos(), h.r.Pos())
		}
	})
	t.Run("seek reports the heading it lands in", func(t *testing.T) {
		before := len(h.got(HeadingMsg{}))
		h.run(h.r.Seek(0))
		h.settle()
		if h.r.Pos() != 0 || len(h.got(HeadingMsg{})) <= before {
			t.Errorf("pos %d, heading messages %d to %d", h.r.Pos(), before, len(h.got(HeadingMsg{})))
		}
	})
	t.Run("quit key is a DoneMsg, never tea.Quit", func(t *testing.T) {
		h.r.Focus()
		h.press("q")
		done := h.got(DoneMsg{})
		if len(done) != 1 || done[0].(DoneMsg).ID != "a" || done[0].(DoneMsg).Reason != Quit {
			t.Fatalf("done messages %+v, want one Quit from a", done)
		}
		if h.quits != 0 {
			t.Error("tea.Quit came from the reader")
		}
	})
}

func TestStartAtHeading(t *testing.T) {
	two := 1
	tests := []struct {
		name    string
		o       Options
		title   string
		wantErr bool
	}{
		{"by title", Options{StartTitle: "Two"}, "Two", false},
		{"title ignores case", Options{StartTitle: "three"}, "Three", false},
		{"by index", Options{StartHeading: &two}, "Two", false},
		{"no such title", Options{StartTitle: "Nine"}, "", true},
		{"index out of range", Options{StartHeading: new(int)}, "One", false},
		{"two starts", Options{StartTitle: "Two", StartPos: new(int)}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.o.Markdown = true
			r, err := FromString(guide, tt.o)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error %v, want error %v", err, tt.wantErr)
			}
			if err == nil {
				if h, _ := r.Heading(); h.Title != tt.title {
					t.Errorf("starts in %q, want %q", h.Title, tt.title)
				}
			}
		})
	}
	t.Run("an explicit start beats the saved place", func(t *testing.T) {
		store := &memStore{saved: map[string]Position{"k": {Pos: 8}}}
		r, err := FromString(guide, Options{Markdown: true, Store: store, Key: "k", StartTitle: "Two"})
		if err != nil {
			t.Fatal(err)
		}
		if h, _ := r.Heading(); h.Title != "Two" {
			t.Errorf("starts in %q", h.Title)
		}
	})
}

func TestTwoReadersShareNothing(t *testing.T) {
	clk := newClock()
	a := sized(t, Options{ID: "a", Clock: clk, WPM: 60}, guide)
	b := sized(t, Options{ID: "b", Clock: clk, WPM: 60, Keys: map[string][]string{"quit": {"u"}}}, guide)
	a.Focus()
	b.Focus()
	ha, hb := newHost(t, a), newHost(t, b)

	ha.press(" ")
	hb.press(" ")
	clk.WaitCreated(2)
	clk.Advance(5 * time.Second)
	// the host hands every message to every reader
	for range 2 {
		select {
		case msg := <-ha.inbox:
			ha.send(msg)
			hb.send(msg)
		case msg := <-hb.inbox:
			hb.send(msg)
			ha.send(msg)
		case <-time.After(2 * time.Second):
			t.Fatal("no word came")
		}
	}
	if ha.r.Pos() != 1 || hb.r.Pos() != 1 {
		t.Errorf("positions %d and %d, want 1 each: one word each, not two for one", ha.r.Pos(), hb.r.Pos())
	}

	ha.press("q")
	if len(ha.got(DoneMsg{})) != 1 {
		t.Error("q did not quit reader a")
	}
	hb.press("q")
	if len(hb.got(DoneMsg{})) != 0 {
		t.Error("q quit reader b, which rebound quit to x")
	}
	hb.press("u")
	if len(hb.got(DoneMsg{})) != 1 {
		t.Error("u did not quit reader b")
	}
	if ha2 := sized(t, Options{}, guide); ha2.in.Pos() != 0 {
		t.Error("a new reader did not start fresh")
	}
}

func TestKeysOption(t *testing.T) {
	tests := []struct {
		name string
		keys map[string][]string
		ok   bool
	}{
		{"none", nil, true},
		{"rebind", map[string][]string{"quit": {"Q"}}, true},
		{"unbind", map[string][]string{"quit": {}}, true},
		{"unknown action", map[string][]string{"fly": {"f"}}, false},
		{"not a key", map[string][]string{"quit": {"ctrl+Q"}}, false},
		{"clash", map[string][]string{"quit": {"space"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FromString(guide, Options{Keys: tt.keys})
			if (err == nil) != tt.ok {
				t.Errorf("error %v, want ok %v", err, tt.ok)
			}
		})
	}
}

func TestModeAndPresetAreChecked(t *testing.T) {
	tests := []struct {
		name string
		o    Options
		ok   bool
	}{
		{"defaults", Options{}, true},
		{"a mode", Options{Mode: "scroll"}, true},
		{"a preset", Options{Preset: "quiet"}, true},
		{"bogus mode", Options{Mode: "bogus"}, false},
		{"bogus preset", Options{Preset: "zzz"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := FromString("x", tt.o); (err == nil) != tt.ok {
				t.Errorf("error %v, want ok %v", err, tt.ok)
			}
		})
	}
}

func TestBlurAlwaysReportsAndAZeroThemeIsTheDefault(t *testing.T) {
	r := sized(t, Options{ID: "a"}, guide)
	r.Focus()
	h := newHost(t, r)
	h.run(h.r.Blur())
	h.settle()
	if got := h.got(PositionMsg{}); len(got) != 1 || got[0].(PositionMsg).ID != "a" {
		t.Errorf("position messages %+v, want one from a though nothing moved", got)
	}
	plain := sized(t, Options{Color: true}, guide)
	zero := sized(t, Options{Color: true, Theme: &Theme{}}, guide)
	if plain.Render() != zero.Render() {
		t.Error("a zero Theme draws differently from the default")
	}
}

func TestNothingQuitsOrWrites(t *testing.T) {
	r := sized(t, Options{Clock: newClock(), ID: "a"}, guide)
	r.Focus()
	h := newHost(t, r)
	out := captureStdout(t, func() {
		for _, keys := range []string{" ", " ", "q", ":q\n", ":q!\n", ":x\n", "yy", "Y", "c"} {
			h.press(keys)
		}
		h.run(h.r.Blur())
		h.settle()
	})
	if out != "" {
		t.Errorf("wrote %q to standard output", out)
	}
	if h.quits != 0 {
		t.Errorf("tea.Quit came %d times", h.quits)
	}
}

func TestCopy(t *testing.T) {
	var sink []string
	tests := []struct {
		name      string
		clipboard func(string) error
		wantCmd   bool // the program is asked to write the clipboard
		wantSink  []string
	}{
		{"through the program by default", nil, true, nil},
		{"through the host's sink", func(s string) error { sink = append(sink, s); return nil }, false, []string{"alpha beta gamma."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink = nil
			one := 1
			r := sized(t, Options{Clipboard: tt.clipboard, StartPos: &one}, guide)
			r.Focus()
			h := newHost(t, r)
			h.press("yy")
			var asked []string
			for _, msg := range h.all {
				if typeName(msg) == "tea.setClipboardMsg" {
					asked = append(asked, reflect.ValueOf(msg).String())
				}
			}
			if tt.wantCmd && !slices.Equal(asked, []string{"alpha beta gamma."}) {
				t.Errorf("clipboard commands %q, want the sentence", asked)
			}
			if !tt.wantCmd && len(asked) != 0 {
				t.Errorf("asked the program for the clipboard despite a sink: %q", asked)
			}
			if !slices.Equal(sink, tt.wantSink) {
				t.Errorf("sink got %q, want %q", sink, tt.wantSink)
			}
			if !strings.Contains(h.r.Render(), "copied: 3 words") {
				t.Errorf("status does not say the copy happened:\n%s", h.r.Render())
			}
		})
	}
}

func TestViewDeclaresWhatItNeeds(t *testing.T) {
	tests := []struct {
		name string
		o    Options
		want Needs
	}{
		{"nothing", Options{}, Needs{}},
		{"mouse", Options{Mouse: true}, Needs{Mouse: true}},
		{"key release", Options{KeyRelease: true}, Needs{KeyRelease: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := sized(t, tt.o, guide)
			if r.Needs() != tt.want {
				t.Errorf("Needs = %+v, want %+v", r.Needs(), tt.want)
			}
			v := r.View()
			if (v.MouseMode != tea.MouseModeNone) != tt.want.Mouse {
				t.Errorf("mouse mode %v for needs %+v", v.MouseMode, tt.want)
			}
			if (v.KeyboardEnhancements != tea.KeyboardEnhancements{}) != tt.want.KeyRelease {
				t.Errorf("keyboard enhancements %+v for needs %+v", v.KeyboardEnhancements, tt.want)
			}
			if v.AltScreen {
				t.Error("the reader asked for the alternate screen, which is the host's")
			}
		})
	}
}

func TestRenderFitsThePane(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w, h := rapid.IntRange(1, 90).Draw(t, "width"), rapid.IntRange(1, 30).Draw(t, "height")
		r, err := FromString(guide, Options{Markdown: true, Color: rapid.Bool().Draw(t, "color")})
		if err != nil {
			t.Fatal(err)
		}
		r.SetSize(w, h)
		r.Focus()
		for _, k := range rapid.SliceOf(rapid.SampledFrom([]string{"t", "j", "k", "/", "?", "i", "K", "n", "esc", "tab", "G", "g", "x"})).Draw(t, "keys") {
			code := rune(k[0])
			switch k {
			case "esc":
				code = tea.KeyEscape
			case "tab":
				code = tea.KeyTab
			}
			msg := tea.KeyPressMsg{Code: code}
			if len(k) == 1 {
				msg.Text = k
			}
			r, _ = r.Update(msg)
		}
		lines := strings.Split(r.Render(), "\n")
		if len(lines) != h {
			t.Fatalf("%d lines in a %dx%d pane", len(lines), w, h)
		}
		for _, l := range lines {
			if cw := ansi.StringWidth(l); cw > w {
				t.Fatalf("line %q is %d cells in a pane %d wide", l, cw, w)
			}
		}
	})
}

func TestFromPathKeepsThePlaceInADirStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plan.md")
	if err := os.WriteFile(path, []byte(guide), 0o644); err != nil {
		t.Fatal(err)
	}
	store := DirStore(filepath.Join(dir, "state"))

	r, err := FromPath(path, Options{Store: store, Clock: newClock()})
	if err != nil {
		t.Fatal(err)
	}
	r.SetSize(40, 10)
	r.Focus()
	h := newHost(t, r)
	h.press("e") // next heading
	moved := h.r.Pos()
	if moved == 0 {
		t.Fatal("e did not move")
	}
	h.press("q")

	again, err := FromPath(path, Options{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if again.Pos() != moved {
		t.Errorf("reopened at %d, want %d", again.Pos(), moved)
	}
	if _, err := FromPath(filepath.Join(dir, "missing.md"), Options{}); err == nil {
		t.Error("a missing file opened")
	}
}

func TestOsmoProgramTuneChangesWhatTheReaderIsBuiltWith(t *testing.T) {
	r := sized(t, Options{OsmoProgramTune: func(o *tui.Options, c *timing.Config) {
		o.Title = "tuned title"
		c.WPM = 123
	}}, guide)
	if first := strings.Split(r.Render(), "\n")[0]; !strings.Contains(first, "tuned title") {
		t.Errorf("first row %q does not show the tuned title", first)
	}
	if !strings.Contains(r.Render(), "123 wpm") {
		t.Errorf("the tuned speed is not shown:\n%s", r.Render())
	}
}

func TestBlocksInPageAndScrollModes(t *testing.T) {
	text := "# Cards\n\n(\"4 cards for: <request>\")\n\n| id | card |\n|---|---|\n| r1 | card1 |\n| r2 | card2 |\n\nafter.\n"
	for _, mode := range []string{"page", "scroll"} {
		t.Run(mode, func(t *testing.T) {
			clk := newClock()
			r := sized(t, Options{ID: "a", Clock: clk, Store: &memStore{}, Mode: mode, WPM: 60}, text)
			r.SetSize(60, 20)
			r.Focus()
			h := newHost(t, r)
			h.press(" ")
			for i := 0; i < 20 && h.r.in.Playing(); i++ {
				waitTimer(t, clk)
				clk.Advance(5 * time.Second)
				h.settle()
			}
			got := h.r.Render()
			if h.r.in.Playing() || !strings.Contains(got, "r1 | card1") || !strings.Contains(got, "r2 | card2") {
				t.Fatalf("the reader should pause at the whole table, playing=%v:\n%s", h.r.in.Playing(), got)
			}
			if mode == "page" && !strings.Contains(got, "<request>") {
				t.Errorf("the angle-bracket text shows:\n%s", got)
			}
			pos := h.r.Pos()
			h.press(" ")
			if !h.r.in.Playing() {
				t.Errorf("space should carry on past the block")
			}
			h.press(" ")
			if h.r.Pos() < pos {
				t.Errorf("went back from %d to %d", pos, h.r.Pos())
			}
		})
	}
}
