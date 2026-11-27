package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// quits is whether pressing the key makes the started reader quit.
func (c configured) quits(t *testing.T, key string) bool {
	t.Helper()
	if c.f.started == nil {
		t.Fatalf("the reader did not start: code %d, stderr %q", c.code, c.stderr)
	}
	m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	_, cmd := m.Update(tea.KeyPressMsg{Code: []rune(key)[0], Text: key})
	if cmd == nil {
		return false
	}
	_, quit := cmd().(tea.QuitMsg)
	return quit
}

func TestReaderUsesTheKeysSection(t *testing.T) {
	doc := write(t, "a.md", "# One\n\nwords here\n")
	tests := []struct {
		name, cfg string
		args      []string
		quitKeys  []string
		stayKeys  []string
	}{
		{"no section keeps home", `{}`, nil, []string{"q"}, []string{"x"}},
		{"rebinding quit", `{"keys": {"bind": {"quit": ["x"]}}}`, nil, []string{"x"}, []string{"q"}},
		{"vim keeps q and adds nothing for x", `{"keys": {"preset": "vim"}}`, nil, []string{"q"}, []string{"x"}},
		{"quit moved to ctrl+c only", `{"keys": {"bind": {"quit": ["ctrl+c"]}}}`, nil, nil, []string{"q", "x"}},
		{"--no-config ignores the section", `{"keys": {"bind": {"quit": ["x"]}}}`, []string{"--no-config"}, []string{"q"}, []string{"x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, nil, append(tt.args, doc)...)
			for _, k := range tt.quitKeys {
				if !c.quits(t, k) {
					t.Errorf("%q does not quit", k)
				}
			}
			for _, k := range tt.stayKeys {
				if c.quits(t, k) {
					t.Errorf("%q quits", k)
				}
			}
		})
	}
}

func TestReaderRefusesAClashingKeysSection(t *testing.T) {
	doc := write(t, "a.md", "words\n")
	tests := []struct {
		name, cfg string
		want      []string
	}{
		{"two actions on a key", `{"keys": {"bind": {"play_pause": ["q"]}}}`, []string{`"q" is bound to both`, "play_pause", "quit"}},
		{"unknown preset", `{"keys": {"preset": "emacs"}}`, []string{`unknown preset "emacs"`}},
		{"key the reader cannot produce", `{"keys": {"bind": {"quit": ["Ctrl+Q"]}}}`, []string{`"Ctrl+Q"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, nil, doc)
			if c.code != 1 || c.f.runs != 0 {
				t.Errorf("code %d, started %d times; want 1 and not started", c.code, c.f.runs)
			}
			for _, w := range append(tt.want, "keys") {
				if !strings.Contains(c.stderr, w) {
					t.Errorf("stderr lacks %q: %q", w, c.stderr)
				}
			}
		})
	}
}
