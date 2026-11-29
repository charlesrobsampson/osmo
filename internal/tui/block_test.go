package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// A code block before the first word, a table in the middle, an image after the
// last word.
const blockText = "```go\nfmt.Println()\n```\n\nalpha beta.\n\n| a | b | c |\n|---|---|---|\n| 1 | 2 | 3 |\n\ngamma delta.\n\n![pic](x.png)\n"

// newBlockTest is a model over Markdown with a clock that ends every wait at
// once, 80 cells wide so the status row is not cut.
func newBlockTest(t interface {
	Helper()
	Fatal(...any)
}, text string, opts ...Options) Model {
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
	m, _ := New(d, e, o).Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	return m.(Model)
}

// atBlock moves the reader to block i, which it is then at.
func atBlock(t *testing.T, m Model, i int) Model {
	t.Helper()
	b, _ := m.doc.Block(i)
	m.engine.Seek(b.Pos)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: m.width, Height: m.height})
	return m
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

// newPageTest is newBlockTest in page mode, where blocks are drawn in the text
// and the reader stops at each.
func newPageTest(t *testing.T, text string, opts ...Options) Model {
	t.Helper()
	o := Options{}
	if len(opts) > 0 {
		o = opts[0]
	}
	o.Mode = "page"
	return newBlockTest(t, text, o)
}

func TestBlockPauseFlow(t *testing.T) {
	m := newPageTest(t, blockText)
	stops := []struct {
		drawn string
		pos   int
	}{
		{"fmt.Println()", 0},
		{"a | b | c", 2},
		{"[image - b to view]", 4},
	}
	for _, s := range stops {
		if m.Playing() || m.engine.Pos() != s.pos || !strings.Contains(m.Render(), s.drawn) {
			t.Fatalf("want a stop at %d with %q drawn, playing=%v pos=%d:\n%s", s.pos, s.drawn, m.Playing(), m.engine.Pos(), m.Render())
		}
		m = key(t, m, space) // carries on past it
	}
	if m.engine.Pos() != 4 || m.Playing() {
		t.Errorf("after the last block the reader should rest at the end, pos %d playing %v:\n%s", m.engine.Pos(), m.Playing(), m.Render())
	}
}

func TestBlockOpenAndClose(t *testing.T) {
	tests := []struct {
		name string
		keys []tea.Msg
		pos  int
		want string
		not  string
	}{
		{"b opens the block whole", []tea.Msg{bKey}, 0, "space resumes", ""},
		{"esc closes it and stays at the block", []tea.Msg{bKey, escape}, 0, "fmt.Println()", "space resumes"},
		{"b opens it again after esc", []tea.Msg{bKey, escape, bKey}, 0, "space resumes", ""},
		{"enter while open goes on to the next word", []tea.Msg{bKey, enter}, 0, "alpha", "space resumes"},
		{"space while open resumes to the next block", []tea.Msg{bKey, space}, 2, "a | b | c", "space resumes"},
		{"esc with nothing open does nothing", []tea.Msg{escape}, 0, "fmt.Println()", "space resumes"},
		{"enter passes a block that is not open", []tea.Msg{enter}, 0, "alpha", "space resumes"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newPageTest(t, blockText)
			for _, k := range tc.keys {
				m = key(t, m, k)
			}
			got := m.Render()
			if m.engine.Pos() != tc.pos || !strings.Contains(got, tc.want) || (tc.not != "" && strings.Contains(got, tc.not)) {
				t.Errorf("want pos %d, %q and not %q, got pos %d:\n%s", tc.pos, tc.want, tc.not, m.engine.Pos(), got)
			}
		})
	}
}

func TestBlockPlaceholders(t *testing.T) {
	tests := []struct {
		name, text, plain, color string
	}{
		{"table", "| a | b | c |\n|---|---|---|\n| 1 | 2 | 3 |\n", "[table - 1 row - b to view]", "[table · 1 row · b to view]"},
		{"table of nine rows", "| a |\n|---|\n" + strings.Repeat("| x |\n", 9), "[table - 9 rows - b to view]", "[table · 9 rows · b to view]"},
		{"code with a language", "```go\na\nb\n```\n", "[code - go - 2 lines - b to view]", "[code · go · 2 lines · b to view]"},
		{"code without one", "```\na\n```\n", "[code - 1 line - b to view]", "[code · 1 line · b to view]"},
		{"diagram", "```mermaid\ngraph TD\n```\n", "[diagram - b to view]", "[diagram · b to view]"},
		{"image", "![pic](x.png)\n", "[image - b to view]", "[image · b to view]"},
	}
	for _, tc := range tests {
		for _, mode := range []string{"pivot", "ticker"} {
			for _, color := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s %s color=%v", tc.name, mode, color), func(t *testing.T) {
					m := newBlockTest(t, tc.text+"\nword.\n", Options{Color: color, Mode: mode})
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
}

func TestBlockPlainMarkerIsASCII(t *testing.T) {
	m := newBlockTest(t, blockText)
	rows := strings.Split(m.Render(), "\n")
	for _, r := range strings.Join(rows[:len(rows)-m.statusRows()], "\n") {
		if r > 127 {
			t.Fatalf("non-ASCII %q in the plain text view:\n%s", r, m.Render())
		}
	}
}

func TestBlockBackToBack(t *testing.T) {
	m := newPageTest(t, "alpha.\n\n```\na\n```\n\n![x](y.png)\n\nbeta.\n")
	m = key(t, m, space) // plays alpha and stops on the first block
	for i, wantN := range []int{2, 1} {
		if m.Playing() || m.engine.Pos() != 1 {
			t.Fatalf("stop %d: want a stop at 1, pos %d playing %v:\n%s", i, m.engine.Pos(), m.Playing(), m.Render())
		}
		if got := progressLine(m); !strings.Contains(got, fmt.Sprintf("+ %d block", wantN)) {
			t.Errorf("stop %d: status %q lacks %d blocks", i, got, wantN)
		}
		m = key(t, m, space)
	}
	if m.engine.Pos() != 2 || strings.Contains(progressLine(m), "block") {
		t.Errorf("after both blocks the reader should be at the end with none left:\n%s", m.Render())
	}
}

func TestBlockCountsFall(t *testing.T) {
	m := newPageTest(t, blockText)
	for _, want := range []string{"+ 3 blocks left", "+ 2 blocks left", "+ 1 block left"} {
		if got := progressLine(m); !strings.Contains(got, want) {
			t.Errorf("status %q lacks %q", got, want)
		}
		m = key(t, m, space)
	}
	if got := progressLine(m); strings.Contains(got, "block") {
		t.Errorf("no block should be left: %q", got)
	}
}

func TestBlockTimeLeftIsWordsPlusCount(t *testing.T) {
	m := newBlockTest(t, "one two three.\n\n```\na\n```\n")
	var words string
	for _, f := range strings.Split(progressLine(m), " · ") {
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
	m := newPageTest(t, blockText).WithBlocks(BlockSettings{doc.BlockCode: BlockSkip, doc.BlockImage: BlockSkip})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 10})
	if got := m.Render(); strings.Contains(got, "fmt.Println()") || !strings.Contains(got, "alpha") {
		t.Fatalf("a skipped block at the start is not drawn and not stopped at:\n%s", got)
	}
	if got := progressLine(m); !strings.Contains(got, "+ 1 block left") {
		t.Errorf("only the table is counted: %q", got)
	}
	m = key(t, m, space)
	if m.engine.Pos() != 2 || !strings.Contains(m.Render(), "a | b | c") {
		t.Fatalf("the table should still pause:\n%s", m.Render())
	}
	m = key(t, m, space)
	if strings.Contains(m.Render(), "[image") {
		t.Errorf("a skipped image is not drawn:\n%s", m.Render())
	}
	if m.engine.Pos() != 4 || m.Playing() {
		t.Errorf("want the end, pos %d playing %v", m.engine.Pos(), m.Playing())
	}
}

func TestBlockSkipHidesThePlaceholder(t *testing.T) {
	for _, mode := range []string{"pivot", "ticker"} {
		m := newBlockTest(t, blockText, Options{Mode: mode}).WithBlocks(BlockSettings{doc.BlockCode: BlockSkip})
		m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 10})
		if got := m.Render(); strings.Contains(got, "[code") || !strings.Contains(got, "alpha") {
			t.Errorf("%s: a skipped block has no placeholder:\n%s", mode, got)
		}
	}
}

func TestBlockSkipOnlyDocument(t *testing.T) {
	m := newBlockTest(t, "```\na\n```\n").WithBlocks(BlockSettings{doc.BlockCode: BlockSkip})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 10})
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
		if m.engine.Pos() != s.pos || strings.Contains(m.Render(), "[code - 1 line - b to view]") != s.marker {
			t.Fatalf("step %d: pos %d marker %v:\n%s", i, m.engine.Pos(), !s.marker, m.Render())
		}
		if got := progressLine(m); s.blocks == "" && strings.Contains(got, "block") || !strings.Contains(got, s.blocks) {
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
	m = key(t, m, bKey)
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
				m = key(t, m, bKey)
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
	if !strings.Contains(m.Render(), "[code - 1 line - b to view]") {
		t.Fatalf("a document of one block shows its placeholder:\n%s", m.Render())
	}
	m = key(t, key(t, m, bKey), space)
	if strings.Contains(m.Render(), "[code") || m.Playing() {
		t.Errorf("resuming at the end of a document with no words should rest:\n%s", m.Render())
	}
}

func TestBlockNoneInPlainText(t *testing.T) {
	m, _, _ := newTest(t, "alpha beta.")
	if got := m.Render(); strings.Contains(got, "[") || strings.Contains(progressLine(m), "block") {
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
	for _, want := range []string{"open the block shown whole", "carry on after it", "close it and go back to where reading was"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestBlockEnterStepsSpacePlays(t *testing.T) {
	both := "```\na\n```\n\n| x | y |\n|---|---|\n| 1 | 2 |\n\nword.\n"
	tests := []struct {
		name    string
		text    string
		keys    []tea.Msg
		playing bool
		pos     int
		shows   string
	}{
		{"enter passes the block and stays paused", blockText, []tea.Msg{enter}, false, 0, "alpha"},
		{"space carries on past it", blockText, []tea.Msg{space}, true, 0, ""},
		{"b then enter leaves the reader paused on the word after", blockText, []tea.Msg{bKey, enter}, false, 0, "alpha"},
		{"b then space carries on", blockText, []tea.Msg{bKey, space}, true, 0, ""},
		{"enter then space plays from the word", blockText, []tea.Msg{enter, space}, true, 0, ""},
		{"back to back: enter passes one block at a time", both, []tea.Msg{enter}, false, 0, "x | y"},
		{"back to back: enter all the way to the word", both, []tea.Msg{enter, enter}, false, 0, "word."},
		{"back to back: space stops at the second block", both, []tea.Msg{space}, false, 0, "x | y"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newPageTest(t, tc.text)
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
	m := resize(t, newBlockTest(t, blockText), 80, 10)
	m = key(t, m, bKey)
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
				m = atBlock(t, m, 0)
				if focus && !m.treeShown() || m.sideCols() == 0 {
					t.Fatalf("the tree should be on screen:\n%s", m.Render())
				}
				if got := m.Render(); !strings.Contains(got, "[code - go - 1 line - b to view]") {
					t.Errorf("the placeholder should show:\n%s", got)
				}
				m = key(t, m, bKey)
				if got := m.Render(); !strings.Contains(got, "fmt.Println()") {
					t.Errorf("b should open the block:\n%s", got)
				}
			})
		}
	}
}
