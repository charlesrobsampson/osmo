package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func headingsDoc(n int, title string) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "# %s %d\n\nword%d.\n\n", title, i, i)
	}
	return sb.String()
}

func numberedModel(t *testing.T, text string, w, h int, opts Options) Model {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	clk := timing.NewFakeClock()
	opts.Clock = clk
	m := New(d, timing.New(d, timing.DefaultConfig(), clk), opts)
	m = tsize(t, m, w, h)
	return tkey(t, m, "t")
}

// treeRow is the first tree row that holds text, cut at the column bar.
func treeRow(m Model, text string) string {
	for _, line := range screenLines(m) {
		if strings.Contains(line, text) {
			return line
		}
	}
	return ""
}

// numberOf is the number a tree row shows after its two marker cells.
func numberOf(row string) string {
	f := strings.Fields(strings.TrimPrefix(row, row[:min(2, len(row))]))
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

func TestTreeNumbersFollowTheSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []string
		want map[string]string
	}{
		{"selection on the section read", nil, map[string]string{"Heading 0": "0", "Heading 1": "1", "Heading 9": "9"}},
		{"after j", []string{"j"}, map[string]string{"Heading 0": "1", "Heading 1": "0", "Heading 3": "2"}},
		{"after 7j", []string{"7", "j"}, map[string]string{"Heading 7": "0", "Heading 0": "7", "Heading 11": "4"}},
		{"after j j k", []string{"j", "j", "k"}, map[string]string{"Heading 1": "0", "Heading 2": "1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := numberedModel(t, headingsDoc(12, "Heading"), 80, 30, Options{TreeNumbers: true})
			for _, k := range tc.keys {
				m = tkey(t, m, k)
			}
			for heading, want := range tc.want {
				if got := numberOf(treeRow(m, "- "+heading)); got != want {
					t.Errorf("number of %q = %q, want %q (row %q)", heading, got, want, treeRow(m, "- "+heading))
				}
			}
		})
	}
}

func TestTreeNumbersJumpToTheNumberShown(t *testing.T) {
	m := numberedModel(t, headingsDoc(20, "Heading"), 80, 30, Options{TreeNumbers: true})
	m = tkey(t, m, "3")
	m = tkey(t, m, "j")
	var marked string
	for _, line := range screenLines(m) {
		if strings.Contains(line, "|") && numberOf(line) == "7" {
			marked = strings.TrimSpace(strings.SplitN(line[strings.Index(line, "- ")+2:], "|", 2)[0])
			break
		}
	}
	if marked != "Heading 10" {
		t.Fatalf("heading marked 7 from entry 3 = %q, want Heading 10", marked)
	}
	m = tkey(t, m, "7")
	m = tkey(t, m, "j")
	m = tkey(t, m, "enter")
	if got := m.headingAt(m.engine.Pos()); got != "Heading 10" {
		t.Errorf("after 7j and enter reading %q, want Heading 10", got)
	}
}

func TestTreeNumbersOffShowNothing(t *testing.T) {
	m := numberedModel(t, headingsDoc(12, "Heading"), 80, 30, Options{})
	if row := treeRow(m, "Heading 1"); !strings.Contains(row, "  - Heading 1") && !strings.Contains(row, "> - Heading 1") {
		t.Errorf("row = %q", row)
	}
	for _, line := range screenLines(m) {
		if strings.Contains(line, "0 - Heading") && !strings.Contains(line, "10 - ") {
			t.Errorf("a number shows with the setting off: %q", line)
		}
	}
}

func TestTreeNumbersCostColumnsWithoutCuttingWhatFit(t *testing.T) {
	const title = "A heading of a good length"
	text := headingsDoc(120, title)
	for _, tc := range []struct {
		name    string
		w       int
		numbers bool
		cut     bool
	}{
		{"off, room", 120, false, false},
		{"on, room", 120, true, false},
		{"on, no room", 60, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := numberedModel(t, text, tc.w, 30, Options{TreeNumbers: tc.numbers})
			row := treeRow(m, "A heading")
			if whole := strings.Contains(row, title+" 0"); whole == tc.cut {
				t.Errorf("row %q: whole heading shown = %v, want %v", row, whole, !tc.cut)
			}
			if tc.cut && !strings.Contains(row, "…") {
				t.Errorf("cut row %q does not end in an ellipsis", row)
			}
		})
	}
}

func TestSetTreeNumbers(t *testing.T) {
	m, fs := cmdModel(t, Options{})
	m = tkey(t, m, "t")
	if row := treeRow(m, "One"); numberOf(row) == "0" {
		t.Fatalf("numbers shown before the setting: %q", row)
	}
	m, _ = command(t, m, "set tree_numbers=relative")
	if got := fs.vals["tree_numbers"]; got != "relative" {
		t.Fatalf("setting = %q", got)
	}
	if row := treeRow(m, "One"); numberOf(row) != "0" {
		t.Errorf("row after :set = %q, want the selected row marked 0", row)
	}
	m, _ = command(t, m, "set tree_numbers=off")
	if row := treeRow(m, "One"); numberOf(row) == "0" {
		t.Errorf("row after off = %q", row)
	}
}
