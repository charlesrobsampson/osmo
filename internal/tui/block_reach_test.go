package tui

import (
	"fmt"
	"strings"
	"testing"
)

// gridTable is wider and taller than any reader below: every cell is unique.
func gridTable(cols, rows int) (string, []string) {
	var sb strings.Builder
	var cells []string
	row := func(f func(c int) string) {
		sb.WriteString("|")
		for c := 0; c < cols; c++ {
			s := f(c)
			cells = append(cells, s)
			sb.WriteString(" " + s + " |")
		}
		sb.WriteString("\n")
	}
	row(func(c int) string { return fmt.Sprintf("H%dxx", c) })
	sb.WriteString("|" + strings.Repeat("---|", cols) + "\n")
	for r := 0; r < rows; r++ {
		row(func(c int) string { return fmt.Sprintf("r%dc%d", r, c) })
	}
	return sb.String(), cells
}

func TestTableEveryCellReachable(t *testing.T) {
	sizes := []struct{ w, h int }{{20, 7}, {40, 9}, {80, 12}, {120, 24}}
	for _, size := range sizes {
		for _, tree := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d tree=%v", size.w, size.h, tree), func(t *testing.T) {
				src, cells := gridTable(9, 14)
				m := newBlockTest(t, src+"\nword.\n")
				m = resize(t, m, size.w, size.h)
				m.treeOpen = tree
				m = key(t, m, space)
				seen := map[string]bool{}
				look := func() {
					screen := m.Render()
					for _, c := range cells {
						if strings.Contains(screen, c) {
							seen[c] = true
						}
					}
				}
				look()
				for r := 0; r < 16; r++ {
					for c := 0; c < 12; c++ {
						look()
						m, _ = send(t, m, press('l'))
					}
					for c := 0; c < 12; c++ {
						m, _ = send(t, m, press('h'))
					}
					m, _ = send(t, m, press('j'))
				}
				for _, c := range cells {
					if !seen[c] {
						t.Errorf("%s never shown:\n%s", c, m.Render())
						return
					}
				}
			})
		}
	}
}
func TestTableLongCellReachable(t *testing.T) {
	tail := "TAILEND"
	src := "| name | note |\n|---|---|\n| a | " + strings.Repeat("word ", 12) + tail + " |\n| b | short |\n"
	for _, w := range []int{20, 40, 80} {
		for _, tree := range []bool{false, true} {
			t.Run(fmt.Sprintf("w=%d tree=%v", w, tree), func(t *testing.T) {
				m := resize(t, newBlockTest(t, src+"\nword.\n"), w, 10)
				m.treeOpen = tree
				m = key(t, m, space)
				got := ""
				for i := 0; i < 8; i++ {
					got += m.Render()
					m, _ = send(t, m, press('j'))
					m, _ = send(t, m, press('l'))
				}
				if !strings.Contains(got, tail) {
					t.Errorf("end of the long cell never shown:\n%s", m.Render())
				}
			})
		}
	}
}
