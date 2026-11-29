package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

const presetText = "# One\n\nalpha beta gamma delta.\n\n## Two\n\nepsilon zeta eta theta.\n\n# Three\n\niota kappa.\n"

var tabKey = tea.KeyPressMsg{Code: tea.KeyTab}

func newPresetModel(t *testing.T, w, h int) Model {
	t.Helper()
	m, _, _ := newTestMD(t, presetText)
	return resize(t, m, w, h)
}

// toPreset presses Tab until the model is on the named preset.
func toPreset(t *testing.T, m Model, name string) Model {
	t.Helper()
	for range layout.Presets() {
		if m.preset().Name == name {
			return m
		}
		m, _ = send(t, m, tabKey)
	}
	t.Fatalf("no preset %q", name)
	return m
}

// readerCells is what the reader rectangle shows.
func readerCells(t *testing.T, m Model) (layout.Rect, []string) {
	t.Helper()
	var r layout.Rect
	for _, p := range m.place(m.paused()) {
		if p.Slot == layout.SlotReader {
			r = p.Rect
		}
	}
	lines := strings.Split(m.Render(), "\n")[m.height-m.statusRows()-m.paneRows():]
	cells := make([]string, r.H)
	for i := range cells {
		row := []rune(lines[r.Y+i])
		for len(row) < r.X+r.W {
			row = append(row, ' ')
		}
		cells[i] = string(row[r.X : r.X+r.W])
	}
	return r, cells
}

func TestPresetGoldens(t *testing.T) {
	var b strings.Builder
	for _, size := range [][2]int{{80, 24}, {40, 9}} {
		for _, p := range layout.Presets() {
			m := toPreset(t, newPresetModel(t, size[0], size[1]), p.Name)
			states := []string{"paused"}
			if p.Reveal {
				states = append(states, "flowing")
			}
			for _, state := range states {
				if state == "flowing" {
					m, _ = send(t, m, space)
				}
				fmt.Fprintf(&b, "== %s %dx%d %s\n", p.Name, size[0], size[1], state)
				for _, l := range strings.Split(m.Render(), "\n") {
					fmt.Fprintf(&b, "|%s|\n", l)
				}
			}
		}
	}
	golden(t, "testdata/presets.golden", b.String())
}

func TestReaderCellStaysPut(t *testing.T) {
	for _, p := range layout.Presets() {
		t.Run(p.Name, func(t *testing.T) {
			m := toPreset(t, newPresetModel(t, 80, 24), p.Name)
			rect, paused := readerCells(t, m)
			m, _ = send(t, m, space)
			if !m.Playing() {
				t.Fatal("space did not play")
			}
			rectFlowing, flowing := readerCells(t, m)
			m, _ = send(t, m, space)
			rectAgain, again := readerCells(t, m)
			if rect != rectFlowing || rect != rectAgain {
				t.Errorf("reader rectangle moved: %v, %v, %v", rect, rectFlowing, rectAgain)
			}
			if strings.Join(paused, "\n") != strings.Join(flowing, "\n") || strings.Join(paused, "\n") != strings.Join(again, "\n") {
				t.Errorf("reader cells changed between paused, flowing and paused again:\n%s\n--\n%s", strings.Join(paused, "\n"), strings.Join(flowing, "\n"))
			}
		})
	}
}

func TestRevealOnPause(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "pop")
	outside := func(m Model) string {
		rect, _ := readerCells(t, m)
		var b strings.Builder
		for y, l := range strings.Split(m.Render(), "\n")[:m.height-m.statusRows()] {
			for x, c := range []rune(l) {
				if x < rect.X || x >= rect.X+rect.W || y < rect.Y || y >= rect.Y+rect.H {
					b.WriteRune(c)
				}
			}
		}
		return strings.TrimSpace(b.String())
	}
	if got := outside(m); got == "" {
		t.Fatal("paused pop shows nothing around the reader")
	}
	m, _ = send(t, m, space)
	if got := outside(m); got != "" {
		t.Errorf("flowing pop is not blank around the reader: %q", got)
	}
	m, _ = send(t, m, space)
	if got := outside(m); got == "" {
		t.Error("pausing did not fill the panes")
	}
}

func TestTabCyclesPresets(t *testing.T) {
	m := newPresetModel(t, 80, 24)
	want := []string{"quiet", "guided", "dash", "cockpit", "pop", "bare", "quiet"}
	if got := m.preset().Name; got != want[0] {
		t.Fatalf("starts on %q, want %q", got, want[0])
	}
	for _, name := range want[1:] {
		m, _ = send(t, m, tabKey)
		if got := m.preset().Name; got != name {
			t.Fatalf("Tab went to %q, want %q", got, name)
		}
	}
}

func TestTogglesShowAndHidePanes(t *testing.T) {
	tests := []struct {
		name string
		key  rune
		off  rune
		want string // what appears on screen
	}{
		{"i shows the stats", 'i', 'i', "speed 60 wpm"},
		{"K shows the keys", 'K', 'K', "for all keys"},
		{"t shows the tree", 't', 'o', ">*- - One"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newPresetModel(t, 80, 24)
			if strings.Contains(m.Render(), tc.want) {
				t.Fatalf("%q on screen before the toggle", tc.want)
			}
			m, _ = send(t, m, press(tc.key))
			if !strings.Contains(m.Render(), tc.want) {
				t.Errorf("%q missing after %c:\n%s", tc.want, tc.key, m.Render())
			}
			m, _ = send(t, m, press(tc.off))
			if strings.Contains(m.Render(), tc.want) {
				t.Errorf("%q still shown after %c", tc.want, tc.off)
			}
		})
	}
}

func TestTabClearsToggles(t *testing.T) {
	m := newPresetModel(t, 80, 24)
	m, _ = typeKeys(t, m, "iK")
	if !strings.Contains(m.Render(), "speed 60 wpm") {
		t.Fatal("stats not shown")
	}
	m, _ = send(t, m, tabKey) // guided: keys only
	got := m.Render()
	if strings.Contains(got, "speed 60 wpm") || !strings.Contains(got, "for all keys") {
		t.Errorf("guided did not start from its own panes:\n%s", got)
	}
	m, _ = send(t, m, press('K'))
	m, _ = send(t, m, tabKey)
	m, _ = send(t, m, tabKey)
	m, _ = send(t, m, tabKey) // pop
	m, _ = send(t, m, press('K'))
	m, _ = send(t, m, tabKey) // bare
	m, _ = send(t, m, tabKey) // quiet
	if got := m.Render(); strings.Contains(got, "for all keys") {
		t.Errorf("a toggle outlived its preset:\n%s", got)
	}
}

func TestPanesDropOnSmallScreens(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 40, 11), "cockpit")
	got := m.Render()
	for _, gone := range []string{"speed 60 wpm", ">*- - One"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q on a 40 column screen:\n%s", gone, got)
		}
	}
	if !strings.Contains(got, "for all keys") {
		t.Errorf("keys row missing on an 11 row screen:\n%s", got)
	}
	for _, h := range []int{6, 10} {
		short := toPreset(t, newPresetModel(t, 80, h), "cockpit")
		if strings.Contains(short.Render(), "for all keys") {
			t.Errorf("keys row on a %d row screen:\n%s", h, short.Render())
		}
	}
}

func TestTabbedSlotCyclesPanes(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "dash")
	shows := func(m Model, s string) bool { return strings.Contains(m.Render(), s) }
	steps := []struct {
		press      tea.Msg
		stats, key bool
	}{
		{nil, true, false},
		{press('T'), false, true},
		{press('T'), true, false},
		{press('K'), false, true},
		{press('i'), true, false},
		{press('i'), false, false},
		{press('T'), false, false}, // a hidden slot has no tab to cycle
		{press('K'), false, true},
		{press('K'), false, false},
	}
	for i, s := range steps {
		if s.press != nil {
			m, _ = send(t, m, s.press)
		}
		if shows(m, "speed 60 wpm") != s.stats || shows(m, "copy:") != s.key {
			t.Fatalf("step %d: stats shown %v, keys shown %v, want %v, %v:\n%s",
				i, shows(m, "speed 60 wpm"), shows(m, "copy:"), s.stats, s.key, m.Render())
		}
	}
}

func TestTabKeyStaysWithTheMarksList(t *testing.T) {
	m := newPresetModel(t, 80, 24)
	m, _ = send(t, m, press('M'))
	m, _ = send(t, m, tabKey)
	if got := m.preset().Name; got != "quiet" {
		t.Errorf("Tab inside the marks list moved to %q", got)
	}
}

func TestSearchPromptTakesToggleKeys(t *testing.T) {
	m := newPresetModel(t, 80, 24)
	m, _ = typeKeys(t, m, "/i?T")
	if m.stats || m.keysOpen {
		t.Error("typing into the search prompt toggled a pane")
	}
}

func TestCockpitTreeLeavesHoldKeysToTheReader(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "cockpit")
	if !strings.Contains(m.Render(), "*- - One") {
		t.Fatalf("tree not shown:\n%s", m.Render())
	}
	if m.modal() {
		t.Error("a tree the preset shows holds the keyboard")
	}
	m, _ = send(t, m, press('t'))
	if !m.modal() {
		t.Error("t did not give the tree the keys")
	}
}

func TestBareKeepsMessagesAndPrompts(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "bare")
	m, _ = send(t, m, space) // the key after Tab clears the layout message
	lines := strings.Split(m.Render(), "\n")
	if strings.TrimSpace(lines[len(lines)-1]) != "" {
		t.Errorf("bare status row is %q", lines[len(lines)-1])
	}
	m, _ = send(t, m, press('/'))
	lines = strings.Split(m.Render(), "\n")
	if !strings.HasPrefix(lines[len(lines)-1], "/") {
		t.Errorf("search prompt hidden in bare: %q", lines[len(lines)-1])
	}
}

func TestPromptTakesTheMessageRowInEveryPreset(t *testing.T) {
	for _, p := range layout.Presets() {
		t.Run(p.Name, func(t *testing.T) {
			m, _ := send(t, toPreset(t, newPresetModel(t, 80, 24), p.Name), press('/'))
			section, progress, prompt := statusLines(m)
			if !strings.HasPrefix(prompt, "/") {
				t.Errorf("prompt row is %q", prompt)
			}
			if !p.QuietStatus && !strings.Contains(progress, "wpm") {
				t.Errorf("the prompt replaced the progress row: %q", progress)
			}
			wantSection := "One"
			if p.QuietStatus {
				wantSection = ""
			}
			if got := strings.TrimSpace(section); got != wantSection {
				t.Errorf("section row is %q, want %q", got, wantSection)
			}
		})
	}
}

func TestBareAndQuietGiveTheReaderTheSameRectangle(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {40, 9}, {30, 6}, {20, 4}, {10, 2}} {
		bareRect, bare := readerCells(t, toPreset(t, newPresetModel(t, size[0], size[1]), "bare"))
		quietRect, quiet := readerCells(t, toPreset(t, newPresetModel(t, size[0], size[1]), "quiet"))
		if bareRect != quietRect || strings.Join(bare, "\n") != strings.Join(quiet, "\n") {
			t.Errorf("%dx%d: reader moved between bare %v and quiet %v", size[0], size[1], bareRect, quietRect)
		}
	}
}

func TestPopResizeAcrossTheSideLimit(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "pop")
	for _, c := range []struct {
		w         int
		sidePanes bool
	}{{80, true}, {50, false}, {80, true}} {
		m = resize(t, m, c.w, 24)
		rect, paused := readerCells(t, m)
		if got := strings.Contains(m.Render(), "speed 60 wpm"); got != c.sidePanes {
			t.Errorf("width %d: stats shown %v, want %v", c.w, got, c.sidePanes)
		}
		if (rect.W == c.w) == c.sidePanes {
			t.Errorf("width %d: reader is %d cells wide", c.w, rect.W)
		}
		m, _ = send(t, m, space)
		rectFlowing, flowing := readerCells(t, m)
		m, _ = send(t, m, space)
		if rect != rectFlowing || strings.Join(paused, "\n") != strings.Join(flowing, "\n") {
			t.Errorf("width %d: reader changed between paused and flowing", c.w)
		}
	}
}

func TestTabKeyDoesNothingWithoutTabs(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "cockpit")
	m, _ = send(t, m, press('T')) // the first key clears the layout message
	before := m.Render()
	m, _ = send(t, m, press('T'))
	if m.Render() != before {
		t.Error("T changed a screen with no tabbed slot")
	}
}

func TestTabNamesTheLayout(t *testing.T) {
	m := newPresetModel(t, 80, 24)
	for range 2 {
		for range layout.Presets() {
			m, _ = send(t, m, tabKey)
			if want := "layout: " + m.preset().Name; !strings.Contains(lastRow(m), want) {
				t.Errorf("after Tab last row is %q, want %q", lastRow(m), want)
			}
		}
	}
	m, _ = send(t, m, press(' '))
	if row := lastRow(m); strings.TrimSpace(row) != "" {
		t.Errorf("the next key left %q on the message row", row)
	}
}

func TestSetLayoutNamesTheLayout(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m = resize(t, m, 80, 24)
	m = typeLine(t, m, "set layout=cockpit")
	m, _ = send(t, m, enter)
	if row := lastRow(m); !strings.Contains(row, "cockpit") {
		t.Errorf("last row %q does not name the layout", row)
	}
	m, _ = send(t, m, press(' '))
	if row := lastRow(m); strings.TrimSpace(row) != "" {
		t.Errorf("the next key left %q on the message row", row)
	}
}

func TestLayoutNameNeverOverflows(t *testing.T) {
	for h := 1; h <= 30; h++ {
		for _, w := range []int{12, 40, 80} {
			m := newPresetModel(t, w, h)
			for range layout.Presets() {
				m, _ = send(t, m, tabKey)
				lines := screenLines(m)
				cleared, _ := send(t, m, press('T'))
				if got, want := strings.Count(m.Render(), "wpm ·"), strings.Count(cleared.Render(), "wpm ·"); got != want && strings.TrimSpace(lastRow(cleared)) == "" { // without a message row of its own, any message replaces the progress row
					t.Fatalf("%dx%d %s: the layout message changed the progress row: %d wpm, %d without it", w, h, m.preset().Name, got, want)
				}
				if len(lines) > h {
					t.Fatalf("%dx%d %s: %d rows", w, h, m.preset().Name, len(lines))
				}
				for _, l := range lines {
					if cellWidth(l) > w {
						t.Fatalf("%dx%d %s: row %q is wider", w, h, m.preset().Name, l)
					}
				}
			}
		}
	}
}

func TestTabbedStatsHeaderNamesTheLayout(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 100, 24), "dash")
	if !strings.Contains(m.Render(), "[Stats] Keys  dash") {
		t.Errorf("tabbed header does not name the layout:\n%s", m.Render())
	}
	m = toPreset(t, m, "cockpit")
	if strings.Contains(m.Render(), "Stats]") || strings.Contains(m.Render(), "Keys  cockpit") {
		t.Errorf("a preset without tabs got a header:\n%s", m.Render())
	}
}

func TestTabNamesTheSavedLayoutItLandsOn(t *testing.T) {
	m := titled(t, 100, 24, Options{Preset: "dash", Layout: "mine"})
	for range layout.Presets() {
		m, _ = send(t, m, tabKey)
		want := m.preset().Name
		if want == "dash" {
			want = "mine"
		}
		if row := lastRow(m); !strings.Contains(row, "layout: "+want) {
			t.Errorf("on %s the last row is %q, want layout: %s", m.preset().Name, row, want)
		}
	}
	if !strings.Contains(m.Render(), "[Stats] Keys  mine") {
		t.Errorf("the dash header does not name the saved layout:\n%s", m.Render())
	}
}
