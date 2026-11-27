package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func titled(t interface {
	Helper()
	Fatal(...any)
}, w, h int, opts Options) Model {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(presetText))
	if err != nil {
		t.Fatal(err)
	}
	clk := timing.NewFakeClock()
	opts.Clock = clk
	m := New(d, timing.New(d, timing.DefaultConfig(), clk), opts)
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

func firstRow(m Model) string { return strings.SplitN(m.Render(), "\n", 2)[0] }

func TestTitleRowPerPreset(t *testing.T) {
	for _, p := range layout.Presets() {
		t.Run(p.Name, func(t *testing.T) {
			m := toPreset(t, titled(t, 80, 24, Options{Title: "essay.md"}), p.Name)
			want := "essay.md"
			if p.Name == "bare" {
				want = ""
			}
			if got := firstRow(m); strings.TrimSpace(got) != want {
				t.Errorf("first row %q, want %q", got, want)
			}
		})
	}
}

func TestTitleModeNoneAndNoTitleGiveTheRowBack(t *testing.T) {
	for name, opts := range map[string]Options{
		"none":     {Title: "essay.md", TitleMode: TitleNone},
		"no title": {},
	} {
		t.Run(name, func(t *testing.T) {
			m := titled(t, 80, 24, opts)
			if m.title() != "" || strings.Contains(m.Render(), "essay.md") {
				t.Error("title shown")
			}
			if m.paneRows() != 21 {
				t.Errorf("pane rows %d, want 21", m.paneRows())
			}
		})
	}
}

// bare hides the title and quiet shows it; neither has panes, so the reader
// is the same in both.
func TestReaderCellDoesNotMoveWithTheTitle(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {40, 12}, {40, 9}, {30, 6}, {30, 5}} {
		bareRect, bare := readerCells(t, toPreset(t, titled(t, size[0], size[1], Options{Title: "essay.md"}), "bare"))
		quietRect, quiet := readerCells(t, toPreset(t, titled(t, size[0], size[1], Options{Title: "essay.md"}), "quiet"))
		if bareRect != quietRect || strings.Join(bare, "\n") != strings.Join(quiet, "\n") {
			t.Errorf("%dx%d: reader moved between bare %v and quiet %v", size[0], size[1], bareRect, quietRect)
		}
	}
}

func TestTitleCutKeepsTheEndOfTheName(t *testing.T) {
	tests := []struct {
		name  string
		width int
		want  string
	}{
		{"fits", 20, "chapter-one-draft.md"},
		{"cut", 10, "…-draft.md"},
		{"exact", 21, "chapter-one-draft.md"},
		{"narrow", 3, "…md"},
		{"one cell", 1, "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := titled(t, tt.width, 10, Options{Title: "chapter-one-draft.md"})
			if got := strings.TrimSpace(firstRow(m)); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("wide characters", func(t *testing.T) {
		m := titled(t, 6, 10, Options{Title: "日本語の本.md"})
		if got := firstRow(m); got != "…本.md" {
			t.Errorf("got %q", got)
		}
	})
}

func TestTitleCutProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		name := rapid.StringMatching(`[a-z日本 ._-]{1,40}`).Draw(t, "name")
		width := rapid.IntRange(1, 50).Draw(t, "width")
		got := titled(t, width, 10, Options{Title: name}).title()
		if cellWidth(got) > width {
			t.Fatalf("%q is %d cells, over %d", got, cellWidth(got), width)
		}
		if got != name && !strings.HasPrefix(got, ellipsis) || !strings.HasSuffix(name, strings.TrimPrefix(got, ellipsis)) {
			t.Fatalf("%q is not the name %q or its end after an ellipsis", got, name)
		}
	})
}

func TestTitleIsPlainWithoutColor(t *testing.T) {
	if got := firstRow(titled(t, 40, 10, Options{Title: "essay.md"})); strings.Contains(got, "\x1b") {
		t.Errorf("escape sequence in %q", got)
	}
	if got := firstRow(titled(t, 40, 10, Options{Title: "essay.md", Color: true})); !strings.Contains(got, "\x1b") || !strings.Contains(got, "essay.md") {
		t.Errorf("colored title %q lacks style or name", got)
	}
}

func TestPresetsKeepTheTitleRowAndTheReaderRows(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {80, 12}, {40, 9}, {30, 6}, {30, 5}} {
		w, h := size[0], size[1]
		for _, p := range layout.Presets() {
			m := toPreset(t, titled(t, w, h, Options{Title: "essay.md"}), p.Name)
			bare := toPreset(t, titled(t, w, h, Options{}), p.Name)
			if n := len(strings.Split(m.Render(), "\n")); n != h {
				t.Errorf("%s %dx%d: %d lines", p.Name, w, h, n)
			}
			rect, _ := readerCells(t, m)
			noTitle, _ := readerCells(t, bare)
			want := noTitle.H
			if h-m.statusRows() >= titleMinRows {
				want--
			}
			if rect.H != want || rect.Y != 0 {
				t.Errorf("%s %dx%d: reader rows %d from %d, want %d from 0", p.Name, w, h, rect.H, rect.Y, want)
			}
			wantTitle := "essay.md"
			if p.Name == "bare" || h-m.statusRows() < titleMinRows {
				wantTitle = ""
			}
			if got := strings.TrimSpace(firstRow(m)); h-m.statusRows() >= titleMinRows && got != wantTitle {
				t.Errorf("%s %dx%d: first row %q, want %q", p.Name, w, h, got, wantTitle)
			}
		}
	}
}

func TestTitleRowCostsTheListsOneRow(t *testing.T) {
	for _, h := range []int{9, 10, 11} {
		with := titled(t, 80, h, Options{Title: "essay.md"})
		without := titled(t, 80, h, Options{})
		if with.sideRows(0) != without.sideRows(0)-1 {
			t.Errorf("height %d: tree rows %d with a title, %d without", h, with.sideRows(0), without.sideRows(0))
		}
		keys := func(m Model) bool {
			return strings.Contains(toPreset(t, m, "guided").Render(), "for all keys")
		}
		if keys(with) != keys(without) || keys(with) != (h-with.statusRows() >= keysMinRows) {
			t.Errorf("height %d: keys row with title %v, without %v", h, keys(with), keys(without))
		}
	}
}

func TestTitleDropsControlCharacters(t *testing.T) {
	m := titled(t, 40, 10, Options{Title: "a\x1b[31mb\n\tc.md"})
	if got, want := firstRow(m), "a[31mbc.md"; strings.TrimSpace(got) != want {
		t.Errorf("first row %q, want %q", got, want)
	}
	if n := len(strings.Split(m.Render(), "\n")); n != 10 {
		t.Errorf("%d lines, want 10", n)
	}
}
