package tui

import (
	"strings"
	"testing"
)

func TestEveryTableCommandRuns(t *testing.T) {
	for _, c := range commands() {
		t.Run(c.name, func(t *testing.T) {
			m, _, _ := newTest(t, "one two three")
			_, note := m.runCommand(c.name)
			if strings.HasPrefix(note, "unknown command") {
				t.Errorf(":%s is in the table but not run: %s", c.name, note)
			}
			if c.usage == "" || c.about == "" || !strings.HasPrefix(c.example, ":"+c.name) {
				t.Errorf(":%s needs a usage, an explanation and an example starting with it: %+v", c.name, c)
			}
		})
	}
}

func TestUnknownCommandNamesTheTable(t *testing.T) {
	m, _, _ := newTest(t, "one two three")
	_, note := m.runCommand("bogus")
	for _, c := range commands() {
		if !strings.Contains(note, c.name) {
			t.Errorf("%q missing from %q", c.name, note)
		}
	}
}
