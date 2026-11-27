package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// A code block before the first word, a table in the middle, an image after the
// last word.
const blockText = "```go\nfmt.Println()\n```\n\nalpha beta.\n\n| a | b | c |\n|---|---|---|\n| 1 | 2 | 3 |\n\ngamma delta.\n\n![pic](x.png)\n"

// newBlockTest is a model over Markdown with a clock that ends every wait at
// once, 80 cells wide so the status row is not cut.
func newBlockTest(t *testing.T, text string, opts ...Options) Model {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	clk := timing.NewAutoClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	e := timing.New(d, cfg, clk)
	o := Options{Clock: clk}
	if len(opts) > 0 {
		o = opts[0]
		o.Clock = clk
	}
	m, _ := New(d, e, o).Update(tea.WindowSizeMsg{Width: 80, Height: 9})
	return m.(Model)
}

// run follows the reader's own commands until it pauses.
func run(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for i := 0; i < 1000 && m.Playing() && cmd != nil; i++ {
		m, cmd = send(t, m, cmd())
	}
	if m.Playing() {
		t.Fatal("the reader never paused")
	}
	return m
}

// key sends a key and lets the reader play until it pauses.
func key(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	m, cmd := send(t, m, msg)
	return run(t, m, cmd)
}

func lastRow(m Model) string {
	lines := strings.Split(m.Render(), "\n")
	return lines[len(lines)-1]
}

func TestBlockPauseFlow(t *testing.T) {
	m := newBlockTest(t, blockText)
	stops := []struct {
		marker string
		pos    int
	}{
		{"[code go 1 line]", 0},
		{"[table 3x2]", 2},
		{"[image]", 4},
	}
	for _, s := range stops {
		if m.Playing() || m.engine.Pos() != s.pos || !strings.Contains(m.Render(), s.marker) {
			t.Fatalf("want a stop on %s at %d, playing=%v pos=%d:\n%s", s.marker, s.pos, m.Playing(), m.engine.Pos(), m.Render())
		}
		m = key(t, m, space) // opens
		if !strings.Contains(m.Render(), s.marker) || m.Playing() {
			t.Fatalf("opened %s should stay paused:\n%s", s.marker, m.Render())
		}
		m = key(t, m, space) // resumes after it
	}
	if m.engine.Pos() != 4 || strings.Contains(m.Render(), "[") {
		t.Errorf("after the last block the reader should rest on the last word:\n%s", m.Render())
	}
}

func TestBlockOpenAndClose(t *testing.T) {
	tests := []struct {
		name string
		keys []tea.Msg
		want string
		not  string
	}{
		{"enter opens the source", []tea.Msg{enter}, "fmt.Println()", ""},
		{"space opens the source", []tea.Msg{space}, "fmt.Println()", ""},
		{"esc closes and stays on the marker", []tea.Msg{space, escape}, "[code go 1 line]", "fmt.Println()"},
		{"space opens it again after esc", []tea.Msg{enter, escape, space}, "fmt.Println()", ""},
		{"enter while open goes on to the next word", []tea.Msg{space, enter}, "alpha", "fmt.Println()"},
		{"space while open resumes", []tea.Msg{space, space}, "[table 3x2]", "fmt.Println()"},
		{"esc with nothing open does nothing", []tea.Msg{escape}, "[code go 1 line]", "fmt.Println()"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newBlockTest(t, blockText)
			for _, k := range tc.keys {
				m = key(t, m, k)
			}
			got := m.Render()
			if !strings.Contains(got, tc.want) || (tc.not != "" && strings.Contains(got, tc.not)) {
				t.Errorf("want %q and not %q:\n%s", tc.want, tc.not, got)
			}
		})
	}
}

func TestBlockMarkers(t *testing.T) {
	tests := []struct {
		name, text, plain, color string
	}{
		{"table", "| a | b | c |\n|---|---|---|\n| 1 | 2 | 3 |\n", "[table 3x2]", "▣ table 3×2"},
		{"code with a language", "```go\na\nb\n```\n", "[code go 2 lines]", "▣ code go 2 lines"},
		{"code without one", "```\na\n```\n", "[code 1 line]", "▣ code 1 line"},
		{"diagram", "```mermaid\ngraph TD\n```\n", "[diagram mermaid]", "▣ diagram mermaid"},
		{"image", "![pic](x.png)\n", "[image]", "▣ image"},
	}
	for _, tc := range tests {
		for _, color := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s color=%v", tc.name, color), func(t *testing.T) {
				m := newBlockTest(t, tc.text+"\nword.\n", Options{Color: color})
				want := tc.plain
				if color {
					want = tc.color
				}
				if got := m.Render(); !strings.Contains(got, want) {
					t.Errorf("want %q:\n%s", want, got)
				}
			})
		}
	}
}

func TestBlockPlainMarkerIsASCII(t *testing.T) {
	m := newBlockTest(t, blockText)
	rows := strings.Split(m.Render(), "\n")
	for _, r := range strings.Join(rows[:len(rows)-1], "\n") {
		if r > 127 {
			t.Fatalf("non-ASCII %q in the plain text view:\n%s", r, m.Render())
		}
	}
}

func TestBlockBackToBack(t *testing.T) {
	m := newBlockTest(t, "alpha.\n\n```\na\n```\n\n![x](y.png)\n\nbeta.\n")
	m = key(t, m, space) // plays alpha and stops on the first block
	want := []string{"[code 1 line]", "[image]"}
	if m.Playing() {
		t.Fatal("still playing")
	}
	for i, marker := range want {
		if i > 0 {
			m = key(t, m, space) // open
			m = key(t, m, space) // resume
		}
		if m.engine.Pos() != 1 || !strings.Contains(m.Render(), marker) {
			t.Fatalf("stop %d: want %s at 1, pos %d:\n%s", i, marker, m.engine.Pos(), m.Render())
		}
		if got, wantN := lastRow(m), fmt.Sprintf("+ %d block", len(want)-i); !strings.Contains(got, wantN) {
			t.Errorf("stop %d: status %q lacks %q", i, got, wantN)
		}
	}
	m = key(t, m, space)
	m = key(t, m, space)
	if m.engine.Pos() != 2 || strings.Contains(m.Render(), "[") || strings.Contains(lastRow(m), "block") {
		t.Errorf("after both blocks the reader should be at the end with none left:\n%s", m.Render())
	}
}

func TestBlockCountsFall(t *testing.T) {
	m := newBlockTest(t, blockText)
	for _, want := range []string{"+ 3 blocks left", "+ 2 blocks left", "+ 1 block left"} {
		if got := lastRow(m); !strings.Contains(got, want) {
			t.Errorf("status %q lacks %q", got, want)
		}
		m = key(t, m, space)
		m = key(t, m, space)
	}
	if got := lastRow(m); strings.Contains(got, "block") {
		t.Errorf("no block should be left: %q", got)
	}
}

func TestBlockTimeLeftIsWordsPlusCount(t *testing.T) {
	m := newBlockTest(t, "one two three.\n\n```\na\n```\n")
	var words string
	for _, f := range strings.Split(lastRow(m), " · ") {
		if strings.HasSuffix(f, " left") {
			words, _, _ = strings.Cut(f, " +")
		}
	}
	if words != "0:04" && words != "0:05" {
		t.Errorf("words time %q, want the three words alone, not the block estimate", words)
	}
	if got := m.formatTimeLeft(m.left(0)); !strings.HasSuffix(got, "+ 1 block") {
		t.Errorf("stats time %q", got)
	}
}

func TestBlockSkip(t *testing.T) {
	m := newBlockTest(t, blockText).WithBlocks(BlockSettings{doc.BlockCode: BlockSkip, doc.BlockImage: BlockSkip})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 9})
	if got := m.Render(); strings.Contains(got, "[code") || !strings.Contains(got, "alpha") {
		t.Fatalf("a skipped block at the start should be passed silently:\n%s", got)
	}
	if got := lastRow(m); !strings.Contains(got, "+ 1 block left") {
		t.Errorf("only the table is counted: %q", got)
	}
	m = key(t, m, space)
	if m.engine.Pos() != 2 || !strings.Contains(m.Render(), "[table 3x2]") {
		t.Fatalf("the table should still pause:\n%s", m.Render())
	}
	m = key(t, m, space)
	m = key(t, m, space)
	if strings.Contains(m.Render(), "[image]") {
		t.Errorf("a skipped image should not pause:\n%s", m.Render())
	}
	if m.engine.Pos() != 4 || m.Playing() {
		t.Errorf("want the end, pos %d playing %v", m.engine.Pos(), m.Playing())
	}
}

func TestBlockSkipOnlyDocument(t *testing.T) {
	m := newBlockTest(t, "```\na\n```\n").WithBlocks(BlockSettings{doc.BlockCode: BlockSkip})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 9})
	if strings.Contains(m.Render(), "[code") {
		t.Errorf("skipped:\n%s", m.Render())
	}
}

func TestBlockJumps(t *testing.T) {
	m := newBlockTest(t, "one two.\n\n```\nc\n```\n\nthree four.\n")
	steps := []struct {
		key    rune
		pos    int
		marker bool
		blocks string
	}{
		{'l', 2, true, "+ 1 block"},  // lands on the word after the block
		{'l', 3, false, ""},          // jumps over it
		{'h', 2, true, "+ 1 block"},  // back to it
		{'h', 0, false, "+ 1 block"}, // before it
	}
	for i, s := range steps {
		m, _ = send(t, m, press(s.key))
		if m.engine.Pos() != s.pos || strings.Contains(m.Render(), "[code 1 line]") != s.marker {
			t.Fatalf("step %d: pos %d marker %v:\n%s", i, m.engine.Pos(), !s.marker, m.Render())
		}
		if got := lastRow(m); s.blocks == "" && strings.Contains(got, "block") || !strings.Contains(got, s.blocks) {
			t.Errorf("step %d: status %q, want %q", i, got, s.blocks)
		}
	}
}

func TestBlockOpenViewScrolls(t *testing.T) {
	var src strings.Builder
	src.WriteString("```\n")
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&src, "line%02d\n", i)
	}
	src.WriteString("```\n\nword.\n")
	m := newBlockTest(t, src.String())
	m = key(t, m, space)
	got := m.Render()
	if !strings.Contains(got, "line01") || strings.Contains(got, "line20") {
		t.Fatalf("the top of the block should show:\n%s", got)
	}
	m, _ = send(t, m, press('j'))
	m, _ = send(t, m, press('j'))
	if got := m.Render(); strings.Contains(got, "line01") || !strings.Contains(got, "line03") {
		t.Errorf("j should scroll:\n%s", got)
	}
	m, _ = send(t, m, press('k'))
	if got := m.Render(); !strings.Contains(got, "line02") {
		t.Errorf("k should scroll back:\n%s", got)
	}
	for _, line := range strings.Split(m.Render(), "\n") {
		if cellWidth(line) > 80 {
			t.Errorf("line too wide: %q", line)
		}
	}
}

func TestBlockKeysYieldToOtherViews(t *testing.T) {
	m := newBlockTest(t, blockText)
	m, _ = send(t, m, press('/'))
	m, _ = typeKeys(t, m, "a b")
	if strings.Contains(m.Render(), "fmt.Println()") {
		t.Errorf("a space typed in a search must not open the block:\n%s", m.Render())
	}
}

func TestBlockViewShape(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {40, 9}, {20, 3}, {5, 2}, {30, 1}, {1, 1}} {
		for _, opened := range []bool{false, true} {
			m := newBlockTest(t, blockText)
			if opened {
				m = key(t, m, space)
			}
			m = resize(t, m, sz[0], sz[1])
			lines := strings.Split(m.Render(), "\n")
			if len(lines) != sz[1] {
				t.Errorf("%v open=%v: %d lines, want %d", sz, opened, len(lines), sz[1])
			}
			for _, l := range lines {
				if w := cellWidth(l); w > sz[0] {
					t.Errorf("%v open=%v: line of %d cells: %q", sz, opened, w, l)
				}
			}
		}
	}
}

func TestBlockOnlyDocument(t *testing.T) {
	m := newBlockTest(t, "```\nx\n```\n")
	if !strings.Contains(m.Render(), "[code 1 line]") {
		t.Fatalf("a document of one block shows it:\n%s", m.Render())
	}
	m = key(t, m, space)
	m = key(t, m, space)
	if strings.Contains(m.Render(), "[code") || m.Playing() {
		t.Errorf("resuming at the end of a document with no words should rest:\n%s", m.Render())
	}
}

func TestBlockNoneInPlainText(t *testing.T) {
	m, _, _ := newTest(t, "alpha beta.")
	if got := m.Render(); strings.Contains(got, "[") || strings.Contains(lastRow(m), "block") {
		t.Errorf("no blocks, nothing to show:\n%s", got)
	}
}

func TestParseBlockMode(t *testing.T) {
	tests := []struct {
		in      string
		want    BlockMode
		wantErr bool
	}{
		{"pause", BlockPause, false},
		{"skip", BlockSkip, false},
		{"", 0, true},
		{"Pause", 0, true},
		{"hide", 0, true},
	}
	for _, tc := range tests {
		got, err := ParseBlockMode(tc.in)
		if (err != nil) != tc.wantErr || (err == nil && got != tc.want) {
			t.Errorf("ParseBlockMode(%q) = %v, %v", tc.in, got, err)
		}
		if err == nil && got.String() != tc.in {
			t.Errorf("%v.String() = %q, want %q", got, got.String(), tc.in)
		}
	}
}

func TestBlockKeysAreInTheHelp(t *testing.T) {
	m := newBlockTest(t, blockText)
	help := strings.Join(m.helpLines(), "\n")
	for _, want := range []string{"open the block the reader stopped at", "carry on after it", "close it and stay paused"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestBlockEnterStepsSpacePlays(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		keys    []tea.Msg
		playing bool
		pos     int
		shows   string
	}{
		{"enter leaves the reader paused on the word after", blockText, []tea.Msg{space, enter}, false, 0, "alpha"},
		{"space resumes", blockText, []tea.Msg{space, space}, true, 0, ""},
		{"enter then space plays from the word", blockText, []tea.Msg{space, enter, space}, true, 0, ""},
		{"enter on the closed marker only opens", blockText, []tea.Msg{enter}, false, 0, "fmt.Println()"},
		{"back to back: enter reaches the second marker", "```\na\n```\n\n| x | y |\n|---|---|\n| 1 | 2 |\n\nword.\n", []tea.Msg{enter, enter}, false, 0, "[table 2x2]"},
		{"back to back: enter all the way to the word", "```\na\n```\n\n| x | y |\n|---|---|\n| 1 | 2 |\n\nword.\n", []tea.Msg{enter, enter, enter, enter}, false, 0, "word."},
		{"back to back: space stops at the second marker", "```\na\n```\n\n| x | y |\n|---|---|\n| 1 | 2 |\n\nword.\n", []tea.Msg{space, space}, false, 0, "[table 2x2]"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newBlockTest(t, tc.text)
			for i, k := range tc.keys {
				if i == len(tc.keys)-1 && tc.playing {
					m, _ = send(t, m, k)
					break
				}
				m = key(t, m, k)
			}
			if m.Playing() != tc.playing || m.engine.Pos() != tc.pos || !strings.Contains(m.Render(), tc.shows) {
				t.Errorf("want playing=%v pos=%d showing %q, got playing=%v pos=%d:\n%s", tc.playing, tc.pos, tc.shows, m.Playing(), m.engine.Pos(), m.Render())
			}
		})
	}
}

func TestBlockHintSaysWhatKeysDo(t *testing.T) {
	m := resize(t, newBlockTest(t, blockText), 80, 9)
	m = key(t, m, space)
	row := strings.Split(m.Render(), "\n")[0]
	for _, want := range []string{"space resumes", "enter next word", "esc closes"} {
		if !strings.Contains(row, want) {
			t.Errorf("hint %q missing in %q", want, row)
		}
	}
}

func TestBlockMarkerShowsWithPanes(t *testing.T) {
	for i, p := range layout.Presets() {
		preset := p.Name
		for _, focus := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s focus=%v", preset, focus), func(t *testing.T) {
				m := resize(t, newBlockTest(t, "# One\n\n"+blockText), 100, 20)
				m.setPreset(i)
				m.treeOpen, m.treeFocus = true, focus
				m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 20})
				m = key(t, m, space) // plays to the stop before the code block
				if focus && !m.treeShown() || m.sideCols() == 0 {
					t.Fatalf("the tree should be on screen:\n%s", m.Render())
				}
				if got := m.Render(); !strings.Contains(got, "[code go 1 line]") {
					t.Errorf("the marker should show:\n%s", got)
				}
				m = key(t, m, space)
				if got := m.Render(); !strings.Contains(got, "fmt.Println()") {
					t.Errorf("space should open the block:\n%s", got)
				}
			})
		}
	}
}
