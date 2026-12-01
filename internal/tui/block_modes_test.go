package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"pgregory.net/rapid"
)

// jybeText is a section with a table of nine rows and text that CommonMark
// reads as raw HTML.
func jybeText() string {
	var sb strings.Builder
	sb.WriteString("# Cards\n\n(\"4 cards for: <request>\")\n\n| id | card |\n|---|---|\n")
	for i := 1; i <= 9; i++ {
		fmt.Fprintf(&sb, "| r%d | card%d |\n", i, i)
	}
	sb.WriteString("\nafter the table.\n")
	return sb.String()
}

func TestJybeCaseShowsTheWholeTableAndTheAngleText(t *testing.T) {
	for _, mode := range []string{"page", "scroll"} {
		t.Run(mode, func(t *testing.T) {
			m := resize(t, newBlockTest(t, jybeText(), Options{Mode: mode}), 60, 24)
			m = atBlock(t, m, 0)
			got := m.Render()
			for i := 1; i <= 9; i++ {
				if want := fmt.Sprintf("r%d | card%d", i, i); !strings.Contains(got, want) {
					t.Errorf("row %d missing:\n%s", i, got)
				}
			}
			if strings.Contains(got, "b to view") {
				t.Errorf("a table that fits is whole, with no line offering more:\n%s", got)
			}
			if mode == "page" && !strings.Contains(got, `("4 cards for: <request>")`) {
				t.Errorf("the angle-bracket text is shown as it is:\n%s", got)
			}
		})
	}
}

func TestAngleTextShowsInEveryMode(t *testing.T) {
	for _, mode := range []string{"pivot", "ticker", "scroll", "page"} {
		t.Run(mode, func(t *testing.T) {
			m := resize(t, newBlockTest(t, "see <request> and <id>.\n", Options{Mode: mode}), 60, 12)
			var seen strings.Builder
			for i := 0; i < m.doc.WordCount(); i++ {
				m.engine.Seek(i)
				m, _ = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 12})
				seen.WriteString(m.Render())
			}
			for _, want := range []string{"<request>", "<id>"} {
				if !strings.Contains(seen.String(), want) {
					t.Errorf("%s never shown:\n%s", want, seen.String())
				}
			}
		})
	}
}

func TestStreamingModesOpenTheBlockAndEscComesBack(t *testing.T) {
	for _, mode := range []string{"pivot", "ticker"} {
		for _, open := range []tea.Msg{bKey, enter} {
			t.Run(fmt.Sprintf("%s %v", mode, open), func(t *testing.T) {
				m := resize(t, newBlockTest(t, jybeText(), Options{Mode: mode}), 60, 24)
				m = atBlock(t, m, 0)
				pos := m.engine.Pos()
				if got := m.Render(); !strings.Contains(got, "[table - 9 rows - b to view]") || strings.Contains(got, "card3") {
					t.Fatalf("a placeholder in place of the table:\n%s", got)
				}
				m = key(t, m, open)
				got := m.Render()
				for i := 1; i <= 9; i++ {
					if !strings.Contains(got, fmt.Sprintf("card%d", i)) {
						t.Errorf("the open block shows card%d:\n%s", i, got)
					}
				}
				m = key(t, m, escape)
				if m.engine.Pos() != pos || m.Playing() || strings.Contains(m.Render(), "card3") {
					t.Errorf("esc goes back to the same word, pos %d want %d:\n%s", m.engine.Pos(), pos, m.Render())
				}
			})
		}
	}
}

func TestStreamingModesCarryOnPastABlock(t *testing.T) {
	for _, mode := range []string{"pivot", "ticker"} {
		t.Run(mode, func(t *testing.T) {
			m := newBlockTest(t, "one two.\n\n| a |\n|---|\n| 1 |\n\nthree four.\n", Options{Mode: mode})
			m, cmd := send(t, m, space)
			var shown []string
			for i := 0; i < 100 && m.Playing() && cmd != nil; i++ {
				if strings.Contains(m.Render(), "[table - 1 row - b to view]") {
					shown = append(shown, fmt.Sprint(m.engine.Pos()))
				}
				m, cmd = send(t, m, cmd())
			}
			if m.Playing() || m.engine.Pos() != 4 {
				t.Errorf("the reader should read through to the end, pos %d playing %v", m.engine.Pos(), m.Playing())
			}
			if len(shown) == 0 {
				t.Error("the placeholder was never shown while playing")
			}
		})
	}
}

func TestPageModePausesAtABlockAndSpaceCarriesOn(t *testing.T) {
	for _, mode := range []string{"page", "scroll"} {
		t.Run(mode, func(t *testing.T) {
			m := resize(t, newBlockTest(t, jybeText(), Options{Mode: mode}), 60, 24)
			m = key(t, m, space)
			b, _ := m.doc.Block(0)
			if m.Playing() || m.engine.Pos() != b.Pos || !strings.Contains(m.Render(), "r9 | card9") {
				t.Fatalf("paused at the table, drawn whole, pos %d:\n%s", m.engine.Pos(), m.Render())
			}
			m = key(t, m, space)
			if m.engine.Pos() <= b.Pos {
				t.Errorf("space should carry on past the block, pos %d", m.engine.Pos())
			}
		})
	}
}

func TestInlineBlockThatDoesNotFitIsCutAndOffersTheWhole(t *testing.T) {
	wide := "| " + strings.Repeat("column | ", 12) + "z |\n|" + strings.Repeat("---|", 13) + "\n| " + strings.Repeat("v | ", 12) + "end |\n"
	tall := "```\n" + strings.Repeat("a line of code\n", 30) + "last line\n```\n"
	tests := []struct {
		name, src, notShown string
	}{
		{"table wider than the pane", wide + "\nafter.\n", "end"},
		{"code longer than the pane", tall + "\nafter.\n", "last line"},
	}
	for _, tc := range tests {
		for _, mode := range []string{"page", "scroll"} {
			for _, color := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s %s color=%v", tc.name, mode, color), func(t *testing.T) {
					m := resize(t, newBlockTest(t, tc.src, Options{Mode: mode, Color: color}), 60, 12)
					m = atBlock(t, m, 0)
					got := stripSGR(m.Render())
					more := "... b to view"
					if color {
						more = "… b to view"
					}
					if !strings.Contains(got, more) || strings.Contains(got, tc.notShown) {
						t.Fatalf("what fits and %q, not the rest:\n%s", more, got)
					}
					m = key(t, m, bKey)
					if open := m.Render(); !strings.Contains(open, "space resumes") {
						t.Errorf("b opens it full screen:\n%s", open)
					}
				})
			}
		}
	}
}

func TestInlineTableCellsAreCutNeverWrapped(t *testing.T) {
	src := "| name | note |\n|---|---|\n| alpha | " + strings.Repeat("word ", 20) + "|\n| beta | short |\n\nafter.\n"
	for _, mode := range []string{"page", "scroll"} {
		t.Run(mode, func(t *testing.T) {
			m := resize(t, newBlockTest(t, src, Options{Mode: mode}), 40, 16)
			m = atBlock(t, m, 0)
			got := m.Render()
			if n := strings.Count(got, "alpha"); n != 1 {
				t.Errorf("a cell is one row, alpha on %d:\n%s", n, got)
			}
			if !strings.Contains(got, "~") || strings.Count(got, "word word word word word word word word word") > 0 {
				t.Errorf("the long cell is cut with a mark:\n%s", got)
			}
			if !strings.Contains(got, "beta") {
				t.Errorf("rows after it are not pushed off:\n%s", got)
			}
			if opened := key(t, m, bKey).Render(); !strings.Contains(opened, "space resumes") {
				t.Errorf("b offers the whole:\n%s", opened)
			}
		})
	}
}

func TestScrollModeDrawsTheBlockBetweenTheWords(t *testing.T) {
	m := resize(t, newBlockTest(t, "one two.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\nthree four.\n", Options{Mode: "scroll"}), 40, 14)
	m.engine.Seek(1)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 14})
	lines := strings.Split(m.Render(), "\n")
	two, header, three := -1, -1, -1
	for i, l := range lines {
		switch {
		case strings.Contains(l, "two"):
			two = i
		case strings.Contains(l, "a | b"):
			header = i
		case strings.Contains(l, "three"):
			three = i
		}
	}
	if two < 0 || header != two+1 || three < header+3 {
		t.Errorf("the table sits between two and three (rows %d, %d, %d):\n%s", two, header, three, m.Render())
	}
}

func TestBlockViewKeyIsTheKeymapsNotAFixedB(t *testing.T) {
	km, err := keys.FromConfig("vim", nil)
	if err != nil {
		t.Fatal(err)
	}
	m := resize(t, newBlockTest(t, jybeText(), Options{Mode: "pivot", Keymap: km}), 60, 24)
	m = atBlock(t, m, 0)
	m = key(t, m, press('B'))
	if !strings.Contains(m.Render(), "space resumes") {
		t.Errorf("B opens the block in the vim preset:\n%s", m.Render())
	}
}

func TestBlocksInEveryModeFitAnyPane(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w, h := rapid.IntRange(1, 90).Draw(t, "width"), rapid.IntRange(1, 30).Draw(t, "height")
		mode := rapid.SampledFrom([]string{"pivot", "ticker", "scroll", "page"}).Draw(t, "mode")
		color := rapid.Bool().Draw(t, "color")
		m := newBlockTest(t, blockText+"\n"+jybeText()+"\n"+tallCode(), Options{Mode: mode, Color: color})
		next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m = next.(Model)
		pos := rapid.IntRange(0, m.doc.WordCount()).Draw(t, "pos")
		m.engine.Seek(pos)
		for _, k := range rapid.SliceOf(rapid.SampledFrom([]string{"b", "enter", "esc", "j", "k", "h", "l", "space"})).Draw(t, "keys") {
			msg := tea.KeyPressMsg{Code: rune(k[0]), Text: k}
			switch k {
			case "enter":
				msg = enter
			case "esc":
				msg = escape
			case "space":
				msg = space
			}
			next, _ := m.Update(msg)
			m = next.(Model)
		}
		lines := strings.Split(m.Render(), "\n")
		if len(lines) != h {
			t.Fatalf("%d lines in a %dx%d %s pane", len(lines), w, h, mode)
		}
		for _, l := range lines {
			if cw := cellWidth(stripSGR(l)); cw > w {
				t.Fatalf("line %q is %d cells in a pane %d wide", l, cw, w)
			}
		}
	})
}

func tallCode() string {
	return "```\n" + strings.Repeat("a line of code that is long enough to be cut\n", 30) + "```\n\nend.\n"
}

func TestPageModeDoesNotReadPastABlockWhileItsCommandsRun(t *testing.T) {
	for _, mode := range []string{"page", "scroll"} {
		t.Run(mode, func(t *testing.T) {
			m := newBlockTest(t, "one two.\n\n| a |\n|---|\n| 1 |\n\nthree four.\n", Options{Mode: mode})
			m, cmd := send(t, m, space)
			for i := 0; i < 50 && cmd != nil; i++ { // every command the model hands out runs, playing or not
				m, cmd = send(t, m, cmd())
			}
			if m.Playing() || m.engine.Pos() != 2 {
				t.Errorf("the reader stops before the block at 2, pos %d playing %v", m.engine.Pos(), m.Playing())
			}
		})
	}
}

func TestBlockAfterTheLastWordIsStoppedAtAndOpens(t *testing.T) {
	tall := "one two.\n\n```\n" + strings.Repeat("a line of code\n", 30) + "```\n"
	wide := "one two.\n\n| " + strings.Repeat("column | ", 12) + "z |\n|" + strings.Repeat("---|", 13) + "\n| " + strings.Repeat("v | ", 12) + "end |\n"
	for name, src := range map[string]string{"tall code": tall, "wide table": wide} {
		for _, mode := range []string{"page", "scroll"} {
			t.Run(name+" "+mode, func(t *testing.T) {
				m := resize(t, newBlockTest(t, src, Options{Mode: mode}), 60, 12)
				m = key(t, m, space)
				if _, ok := m.blockStop(); !ok || m.Playing() {
					t.Fatalf("the reader stops at the block after the last word:\n%s", m.Render())
				}
				if got := m.Render(); !strings.Contains(got, "... b to view") {
					t.Errorf("the cut block says b opens it:\n%s", got)
				}
				m = key(t, m, bKey)
				if got := m.Render(); !strings.Contains(got, "space resumes") {
					t.Errorf("b opens it:\n%s", got)
				}
			})
		}
	}
}

func TestBOpensTheBlockJustReadPast(t *testing.T) {
	for _, mode := range []string{"pivot", "ticker", "page", "scroll"} {
		t.Run(mode, func(t *testing.T) {
			m := resize(t, newBlockTest(t, "one two.\n\n| a |\n|---|\n| 1 |\n\nthree four five.\n", Options{Mode: mode}), 60, 12)
			m = atBlock(t, m, 0)
			m = key(t, m, space) // past the block, then on to the end or the next stop
			m.engine.Seek(3)
			m, _ = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 12})
			if got := m.Render(); strings.Contains(got, "b to view") {
				t.Fatalf("the placeholder has gone by:\n%s", got)
			}
			m = key(t, m, bKey)
			if got := m.Render(); !strings.Contains(got, "space resumes") || !strings.Contains(got, "a") {
				t.Fatalf("b opens the block behind the reader:\n%s", got)
			}
			m = key(t, m, escape)
			if m.engine.Pos() != 3 || strings.Contains(m.Render(), "space resumes") {
				t.Errorf("esc goes back to the same word, pos %d:\n%s", m.engine.Pos(), m.Render())
			}
		})
	}
}

func TestWideTableInPageSaysBOpensTheWhole(t *testing.T) {
	src := "| name | note |\n|---|---|\n| alpha | " + strings.Repeat("word ", 30) + "|\n\nafter.\n"
	m := resize(t, newBlockTest(t, src, Options{Mode: "page"}), 60, 12)
	m = atBlock(t, m, 0)
	if got := m.Render(); !strings.Contains(got, "... b to view") {
		t.Errorf("a cut cell says b opens it:\n%s", got)
	}
}

func TestOpenTableLabelCountsDataRows(t *testing.T) {
	m := resize(t, newBlockTest(t, "| a | b |\n|---|---|\n"+strings.Repeat("| x | y |\n", 9)), 60, 12)
	if got := key(t, m, bKey).Render(); !strings.Contains(got, "[table 2x9]") {
		t.Errorf("label counts the 9 rows, not the header:\n%s", got)
	}
}

func BenchmarkRenderBesideALargeCodeBlock(b *testing.B) {
	src := "one two.\n\n```go\n" + strings.Repeat("func f() { return 1 } // a comment\n", 2000) + "```\n\nthree four.\n"
	for _, mode := range []string{"page", "scroll"} {
		b.Run(mode, func(b *testing.B) {
			m := newBlockTest(b, src, Options{Mode: mode, Color: true})
			m.engine.Seek(2)
			next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			m = next.(Model)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = m.Render()
			}
		})
	}
}

func TestBlocksSurviveTinyPanes(t *testing.T) {
	src := blockText + "\n" + jybeText() + "\n" + tallCode()
	runs := [][]tea.Msg{
		{bKey, press('j'), press('j'), press('j'), press('k'), press('l'), press('h'), escape},
		{press('l'), bKey, press('j'), press('j'), press('j'), press('j'), escape},
	}
	for _, mode := range []string{"pivot", "ticker", "scroll", "page"} {
		for _, color := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s color %v", mode, color), func(t *testing.T) {
				for w := 0; w <= 3; w++ {
					for h := 0; h <= 3; h++ {
						base := resize(t, newBlockTest(t, src, Options{Mode: mode, Color: color}), w, h)
						for pos := 0; pos <= base.doc.WordCount(); pos++ {
							for _, keysAfter := range runs {
								m := base
								m.engine.Seek(pos)
								for _, k := range keysAfter {
									m = key(t, m, k)
									if w == 0 || h == 0 { // the size is not known yet
										continue
									}
									lines := strings.Split(m.Render(), "\n")
									if len(lines) != h {
										t.Fatalf("%dx%d pos %d: %d lines", w, h, pos, len(lines))
									}
									for _, l := range lines {
										if cw := cellWidth(stripSGR(l)); cw > w {
											t.Fatalf("%dx%d pos %d: line %q is %d cells", w, h, pos, l, cw)
										}
									}
								}
							}
						}
					}
				}
			})
		}
	}
}

func TestOpenBlockScrollsInAOneRowPaneWithoutPanicking(t *testing.T) {
	m := resize(t, newBlockTest(t, blockText+"\n"+jybeText()+"\n"+tallCode(), Options{Mode: "pivot"}), 1, 1)
	m.engine.Seek(2)
	for _, k := range []tea.Msg{press('l'), bKey, press('j'), press('j'), press('j')} {
		m = key(t, m, k)
	}
}
