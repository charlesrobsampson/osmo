package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func TestOptionsSetTheStart(t *testing.T) {
	const text = "alpha beta gamma\n"
	tests := []struct {
		name    string
		opts    Options
		keys    []string
		want    []string
		notWant []string
	}{
		{"default", Options{}, nil, []string{"alpha"}, []string{"beta"}},
		{"mode ticker", Options{Mode: "ticker"}, nil, []string{"beta"}, nil},
		{"unknown mode", Options{Mode: "zoom"}, nil, []string{"alpha"}, []string{"beta"}},
		{"mode keeps cycling", Options{Mode: "page"}, []string{"r"}, []string{"alpha"}, []string{"beta"}},
		{"preset bare", Options{Preset: "bare"}, []string{" "}, nil, []string{"wpm", "a.txt"}},
		{"preset quiet playing", Options{Preset: "quiet"}, []string{" "}, []string{"wpm"}, nil},
		{"preset dash", Options{Preset: "dash"}, nil, []string{"speed"}, nil},
		{"unknown preset", Options{Preset: "loud"}, nil, []string{"wpm"}, []string{"speed"}},
		{"preset keeps cycling", Options{Preset: "guided"}, []string{"tab"}, []string{"speed"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := doc.ParseText(strings.NewReader(text))
			if err != nil {
				t.Fatal(err)
			}
			clk := timing.NewFakeClock()
			tt.opts.Clock = clk
			m := New(d, timing.New(d, timing.DefaultConfig(), clk), tt.opts)
			mm, _ := m.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
			for _, k := range tt.keys {
				key := tea.KeyPressMsg{Code: rune(k[0]), Text: k}
				if k == "tab" {
					key = tea.KeyPressMsg{Code: tea.KeyTab}
				}
				mm, _ = mm.Update(key)
			}
			v := mm.View().Content
			for _, w := range tt.want {
				if !strings.Contains(v, w) {
					t.Errorf("view lacks %q:\n%s", w, v)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(v, w) {
					t.Errorf("view has %q:\n%s", w, v)
				}
			}
		})
	}
}
