package tui

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

func TestSavedLayoutShowsExactlyItsPanes(t *testing.T) {
	tests := []struct {
		name   string
		preset string
		panes  []string
		want   []string // marks of the panes seen
		not    []string
	}{
		{"none", "dash", []string{}, nil, []string{"Tree", "word  1", "[Keys]"}},
		{"the preset's own", "dash", nil, []string{"word  1"}, []string{"Tree"}},
		{"tree and stats in a tabbed preset", "dash", []string{"tree", "stats"}, []string{"Tree", "word  1"}, nil},
		{"the first of the tabs listed", "dash", []string{"keys", "stats"}, []string{"[Keys]"}, []string{"word  1"}},
		{"stats alone in a plain preset", "bare", []string{"stats"}, []string{"word  1"}, []string{"Tree"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := titled(t, 70, 14, Options{Preset: tt.preset, Panes: tt.panes, Layout: "saved"})
			view := m.View().Content
			for _, w := range tt.want {
				if !strings.Contains(view, w) {
					t.Errorf("%q missing:\n%s", w, view)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(view, w) {
					t.Errorf("%q shown:\n%s", w, view)
				}
			}
		})
	}
}

func TestSavedLayoutIsRememberedOnlyWhileTheScreenIsStillIt(t *testing.T) {
	a := layout.Natural()
	m := titled(t, 70, 14, Options{Preset: "bare", Panes: []string{"stats"}, Layout: "mine", Arrangement: &a})
	if got := m.chosenLayout(); got != "mine" {
		t.Fatalf("chosen layout %q at the start", got)
	}
	m.togglePane(tabKeys)
	if got := m.chosenLayout(); got != "" {
		t.Errorf("still %q after a pane was shown", got)
	}
	m.togglePane(tabKeys)
	if got := m.chosenLayout(); got != "mine" {
		t.Errorf("%q after the pane was hidden again, want mine", got)
	}
}
