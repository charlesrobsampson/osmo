package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func helpCommands(t *testing.T, w, h int, color bool) Model {
	t.Helper()
	m, _ := cmdModel(t, Options{Color: color})
	m = resize(t, m, w, h)
	m = typeLine(t, m, "help commands")
	m, _ = send(t, m, enter)
	return m
}

func TestHelpCommandsExplainsEveryCommandInTheTable(t *testing.T) {
	m := helpCommands(t, 100, 100, false)
	got := m.Render()
	for _, c := range commands() {
		for _, want := range []string{c.usage, strings.SplitN(c.about, "\n", 2)[0], "example: " + c.example} {
			if !strings.Contains(got, want) {
				t.Errorf(":%s: %q missing from :help commands:\n%s", c.name, want, got)
			}
		}
	}
}

func TestHelpCommandsViewBehaves(t *testing.T) {
	m := helpCommands(t, 60, 10, false)
	if _, _, message := statusLines(m); !strings.Contains(message, "esc closes") {
		t.Errorf("message row %q does not say how to close", message)
	}
	lines := m.helpLines()
	last := lines[len(lines)-1]
	if strings.Contains(m.Render(), last) {
		t.Fatalf("last line %q visible before scrolling", last)
	}
	for range 200 {
		m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if !strings.Contains(m.Render(), last) {
		t.Errorf("last line %q not reached:\n%s", last, m.Render())
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if helpOpen(m) || strings.Contains(m.Render(), "osmo commands") {
		t.Errorf("esc did not close the help:\n%s", m.Render())
	}
	// :help alone is still the keys.
	m = typeLine(t, m, "help")
	m, _ = send(t, m, enter)
	if got := m.Render(); !strings.Contains(got, "osmo keys") || strings.Contains(got, "osmo commands") {
		t.Errorf(":help alone should list the keys:\n%s", got)
	}
}

func TestHelpSettingStillAnswersOnTheMessageRow(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m = resize(t, m, 60, 12)
	m = typeLine(t, m, "help wpm")
	m, _ = send(t, m, enter)
	if _, _, message := statusLines(m); strings.TrimSpace(message) != "wpm is a setting." || helpOpen(m) {
		t.Errorf("message %q, help open %v", message, helpOpen(m))
	}
}

func TestHelpCommandsGolden(t *testing.T) {
	var b strings.Builder
	for _, color := range []bool{false, true} {
		for _, size := range [][2]int{{70, 40}, {30, 12}} {
			fmt.Fprintf(&b, "color=%v %dx%d\n%s\n\n", color, size[0], size[1], helpCommands(t, size[0], size[1], color).Render())
		}
	}
	golden(t, "testdata/help_commands.golden", b.String())
}
