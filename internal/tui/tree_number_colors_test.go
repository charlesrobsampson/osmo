package tui

import (
	"strings"
	"testing"
)

// treeNumberRows is the tree's rows of a model drawn with the given options,
// cut at the column bar.
func treeNumberRows(m Model) string {
	var rows []string
	for _, l := range screenLines(m) {
		if strings.Contains(l, "Heading") && strings.Contains(l, "┃") {
			rows = append(rows, l[:strings.Index(l, "┃")])
		}
	}
	return strings.Join(rows, "\n") + "\n"
}

func TestTreeNumberColors(t *testing.T) {
	custom := DefaultTheme()
	custom.TreeNumbers, custom.TreeNumberCurrent = 99, 33
	tests := []struct {
		name string
		opts Options
		want []string
		not  []string
	}{
		{"custom colors", Options{Color: true, Theme: custom},
			[]string{"38;5;99m1", "38;5;99m2", "38;5;33m0"}, nil},
		{"defaults", Options{Color: true},
			[]string{"38;5;244m1", "7;31m0"}, []string{"38;5;99m"}},
		{"selected row stays reversed past its number", Options{Color: true, Theme: custom},
			[]string{"\x1b[7m - Heading 0"}, nil},
		{"no color", Options{Theme: custom}, nil, []string{"\x1b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.TreeNumbers = true
			out := treeNumberRows(numberedModel(t, headingsDoc(4, "Heading"), 80, 12, tt.opts))
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("tree lacks %q:\n%q", w, out)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(out, w) {
					t.Errorf("tree has %q:\n%q", w, out)
				}
			}
		})
	}
}

func TestTreeNumberColorsGolden(t *testing.T) {
	theme := DefaultTheme()
	theme.TreeNumbers, theme.TreeNumberCurrent = 99, 33
	m := numberedModel(t, headingsDoc(4, "Heading"), 80, 12, Options{TreeNumbers: true, Color: true, Theme: theme})
	golden(t, "testdata/tree_number_colors.golden", strings.ReplaceAll(treeNumberRows(m), "\x1b", "ESC"))
}

func TestPlainTreeIgnoresNumberColors(t *testing.T) {
	custom := DefaultTheme()
	custom.TreeNumbers, custom.TreeNumberCurrent = 99, 33
	plain := func(theme Theme) string {
		opts := Options{TreeNumbers: true, Color: false, Theme: theme}
		return treeNumberRows(numberedModel(t, headingsDoc(6, "Heading"), 80, 12, opts))
	}
	if a, b := plain(DefaultTheme()), plain(custom); a != b || strings.Contains(a, "\x1b") {
		t.Errorf("plain tree changed with the colors:\n%q\n%q", a, b)
	}
}

func TestSetTreeNumberColorsApplyLive(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{"set colors.tree_numbers=99", "38;5;99m1"},
		{"set colors.tree_number_current=99", "7;38;5;99m0"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m := numberedModel(t, headingsDoc(4, "Heading"), 80, 12, Options{TreeNumbers: true, Color: true, Settings: newFakeSettings()})
			if strings.Contains(treeNumberRows(m), "38;5;99m") {
				t.Fatal("color 99 before it is set")
			}
			m, _ = command(t, m, tt.line)
			if out := treeNumberRows(m); !strings.Contains(out, tt.want) {
				t.Errorf("tree lacks %q:\n%q", tt.want, out)
			}
		})
	}
}
