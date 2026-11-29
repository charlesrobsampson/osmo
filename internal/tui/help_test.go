package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

var pgDown = tea.KeyPressMsg{Code: tea.KeyPgDown}

func helpScreen(t *testing.T, w, h int) Model {
	t.Helper()
	m, _ := send(t, newPresetModel(t, w, h), press('?'))
	return m
}

func TestHelpListsEveryBoundAction(t *testing.T) {
	m := helpScreen(t, 100, 170)
	got := m.Render()
	for _, want := range wantEntries(keys.Home()) {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing from the help:\n%s", want, got)
		}
	}
	for _, want := range []string{"in peek", "in tree", "in search results", "o or esc close (esc only while the tree has the keys)", "j or down next item", "d next level", "in explorer from the reader", "esc or q or ctrl+c back to the document"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing from the help:\n%s", want, got)
		}
	}
}

func TestHelpFollowsTheKeymap(t *testing.T) {
	m := newPresetModel(t, 100, 140)
	km := keys.Home()
	delete(km, "d")
	km["u"] = keys.Peek
	m, _ = send(t, m.WithKeymap(km), press('?'))
	got := m.Render()
	if !strings.Contains(got, "u peek") || !strings.Contains(got, "u next level") || strings.Contains(got, "d next level") {
		t.Errorf("rebinding not shown:\n%s", got)
	}
}

func TestHelpScrollsToTheLastLine(t *testing.T) {
	m := helpScreen(t, 60, 10)
	lines := m.helpLines()
	last := lines[len(lines)-1]
	if strings.Contains(m.Render(), last) {
		t.Fatalf("last line %q visible before scrolling", last)
	}
	for range 200 {
		m, _ = send(t, m, press('j'))
	}
	if !strings.Contains(m.Render(), last) {
		t.Errorf("last line %q not reached:\n%s", last, m.Render())
	}
	end := m.Render()
	m, _ = send(t, m, downKey)
	if m.Render() != end {
		t.Error("scrolled past the last line")
	}
	for range 200 {
		m, _ = send(t, m, upKey)
	}
	if !strings.Contains(m.Render(), "osmo keys") {
		t.Errorf("top not reached:\n%s", m.Render())
	}
	m, _ = send(t, m, pgDown)
	if strings.Contains(m.Render(), "osmo keys") {
		t.Errorf("page down stayed on the first page:\n%s", m.Render())
	}
}

func TestHelpClosesOnQuestionMarkAndEsc(t *testing.T) {
	for name, key := range map[string]tea.KeyPressMsg{"?": press('?'), "esc": escKey} {
		t.Run(name, func(t *testing.T) {
			m := helpScreen(t, 80, 24)
			if !strings.Contains(m.Render(), "osmo keys") {
				t.Fatalf("help not open:\n%s", m.Render())
			}
			m, _ = send(t, m, key)
			if strings.Contains(m.Render(), "osmo keys") {
				t.Errorf("help still open:\n%s", m.Render())
			}
		})
	}
}

func TestHelpKeepsTheReaderStillAndQuits(t *testing.T) {
	m := helpScreen(t, 80, 24)
	at := m.engine.Pos()
	m, _ = typeKeys(t, m, "l ")
	if m.engine.Pos() != at || m.playing {
		t.Error("the reader moved under the help")
	}
	_, cmd := send(t, m, press('q'))
	if cmd == nil {
		t.Error("q did not quit from the help")
	}
}

func TestHelpStopsPlayback(t *testing.T) {
	m := newPresetModel(t, 80, 24)
	m, _ = send(t, m, space)
	m, _ = send(t, m, press('?'))
	if m.playing {
		t.Error("still playing under the help")
	}
}

func TestHelpOpensOverPeekAndReturnsToIt(t *testing.T) {
	m, _, _ := newTestMD(t, peekText)
	m = resize(t, m, 80, 24)
	m, _ = send(t, m, press('d'))
	m, _ = send(t, m, press('?'))
	m, _ = send(t, m, press('y'))
	if strings.Contains(m.Render(), "copied") {
		t.Error("y copied under the help")
	}
	m, _ = send(t, m, escKey)
	if !m.peek.open {
		t.Error("esc closed peek along with the help")
	}
}

func TestHelpDoesNotTakeAQuestionMarkTyped(t *testing.T) {
	m := newPresetModel(t, 80, 24)
	m, _ = typeKeys(t, m, "/?")
	if strings.Contains(m.Render(), "osmo keys") {
		t.Errorf("? typed into the search opened the help:\n%s", m.Render())
	}
}

func TestHelpFitsTheScreen(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {20, 6}, {5, 3}} {
		m := resize(t, helpScreen(t, 80, 24), size[0], size[1])
		lines := strings.Split(m.Render(), "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if cellWidth(l) > size[0] {
				t.Errorf("%v: %q is wider", size, l)
			}
		}
	}
}

func TestKeysRowToggleIsK(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "guided")
	m, _ = send(t, m, press('K'))
	if strings.Contains(m.Render(), "for all keys") {
		t.Error("K did not hide the keys row")
	}
	m, _ = send(t, m, press('?'))
	if strings.Contains(m.Render(), "for all keys") || !strings.Contains(m.Render(), "osmo keys") {
		t.Errorf("? did not open the help:\n%s", m.Render())
	}
}

func TestHelpListsTheCopyKeyOfPeek(t *testing.T) {
	m := helpScreen(t, 100, 170)
	if got := m.Render(); !strings.Contains(got, "y copy what is shown") {
		t.Errorf("peek's y missing from the help:\n%s", got)
	}
}

func TestHelpScrollKeys(t *testing.T) {
	m := helpScreen(t, 60, 10)
	steps := []struct {
		key  tea.KeyPressMsg
		want func(top, max int) bool
	}{
		{pgDown, func(top, max int) bool { return top > 0 }},
		{tea.KeyPressMsg{Code: tea.KeyPgUp}, func(top, max int) bool { return top == 0 }},
		{tea.KeyPressMsg{Code: tea.KeyEnd}, func(top, max int) bool { return top == max }},
		{tea.KeyPressMsg{Code: tea.KeyHome}, func(top, max int) bool { return top == 0 }},
	}
	for i, s := range steps {
		m, _ = send(t, m, s.key)
		if top := ext[helpState](m, helpExt).top; !s.want(top, m.helpRange()) {
			t.Errorf("step %d: top = %d of %d", i, top, m.helpRange())
		}
	}
}

func TestHelpStaysInRangeWhenTheWindowGrows(t *testing.T) {
	m := helpScreen(t, 60, 10)
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyEnd})
	m = resize(t, m, 60, 40)
	if top := ext[helpState](m, helpExt).top; top > m.helpRange() {
		t.Errorf("top %d past the range %d after growing", top, m.helpRange())
	}
	if !strings.Contains(m.Render(), "in help") {
		t.Errorf("last section not on screen:\n%s", m.Render())
	}
}
