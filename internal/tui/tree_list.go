package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// listItem is one row of a list. Level is its depth, shown as one dash per
// level (0 for a flat list); Value is the owner's payload, such as a word
// position, and the list never reads it.
type listItem struct {
	Text  string
	Level int
	Value int
	Mark  rune   // drawn before the text, such as ! for a turn that needs a decision; 0 for none
	Time  string // drawn after the mark: when the turn was said, left out of a row that is too narrow for it
	Fold  rune   // drawn before the mark: the state of a section that can fold, a space on a row that cannot but sits among rows that can, 0 for none
}

// list is a scrolling, selectable list of rows. It knows nothing about
// documents or the reader: the tree pane uses it, and so can search, marks and
// the explorer. Methods take and return it by value, like the rest of the
// package.
//
// Two rows can be marked: the selection (where the user's cursor is) and the
// highlight (what the owner says is current, such as the section being read).
// Both show without color: the selection as ">" and the highlight as "*".
type list struct {
	items []listItem
	sel   int // selected item
	hi    int // highlighted item, -1 for none
	top   int // first item in the window
	rows  int // height of the window

	marks map[rune]int // the 256-color number each Mark is drawn in when the list is viewed with color

	numbers                   bool // each row shows its distance from the selection
	numberColor, currentColor int  // 256-color numbers of the distances and of the selected row's 0
}

// label is the text of the row: the dashes for its level, then the text.
func (it listItem) label(withTime bool) string {
	text := it.Text
	if withTime && it.Time != "" {
		text = it.Time + " " + text
	}
	if it.Mark != 0 {
		text = string(it.Mark) + " " + text
	}
	if it.Fold != 0 {
		text = string(it.Fold) + " " + text
	}
	if it.Level > 0 {
		return strings.Repeat("-", it.Level) + " " + text
	}
	return text
}

// listMarkCells is the room the selection and highlight markers take before a label.
const listMarkCells = 2

// numberCells is the room the numbers take before a label: the digits of the
// largest distance the list can show, and a space. 0 when numbers are off.
func (l list) numberCells() int {
	if !l.numbers {
		return 0
	}
	return len(strconv.Itoa(max(len(l.items)-1, 0))) + 1
}

// newList is a list of items with the selection on the first.
func newList(items []listItem) list { return list{items: items, hi: -1} }

// Len is the number of items.
func (l list) Len() int { return len(l.items) }

// Selected returns the selected item.
func (l list) Selected() (listItem, bool) {
	if l.sel < 0 || l.sel >= len(l.items) {
		return listItem{}, false
	}
	return l.items[l.sel], true
}

// Resize sets the window height, keeping the selection in view.
func (l list) Resize(rows int) list {
	l.rows = max(rows, 0)
	return l.reveal()
}

// Move moves the selection by delta, stopping at the ends, and scrolls only as
// far as needed to keep it in view.
func (l list) Move(delta int) list {
	return l.Select(l.sel + delta)
}

// Select selects item i (clamped) and scrolls only as far as needed.
func (l list) Select(i int) list {
	l.sel = clamp(i, 0, len(l.items)-1)
	return l.reveal()
}

// Center selects item i and puts it in the middle of the window, except near
// the ends of the list, where the window stops at the first or last item so no
// blank rows show while there is more to see.
func (l list) Center(i int) list {
	l.sel = clamp(i, 0, len(l.items)-1)
	l.top = clamp(l.sel-l.rows/2, 0, l.maxTop())
	return l
}

// Numbered turns on the distance of each row from the selection, drawn before
// its label (0 on the selected row, like vim's relative numbers).
func (l list) Numbered(on bool) list {
	l.numbers = on
	return l
}

// NumberColors sets the colors of the distances, and of the 0 on the selected
// row, drawn when the list is viewed with color.
func (l list) NumberColors(distance, selected int) list {
	l.numberColor, l.currentColor = distance, selected
	return l
}

// SetItems replaces the items, keeping the selection and the highlight on the
// same rows when they still exist, for a list whose owner added to the end.
func (l list) SetItems(items []listItem) list {
	l.items = items
	l.sel = clamp(l.sel, 0, len(items)-1)
	if l.hi >= len(items) {
		l.hi = -1
	}
	return l.reveal()
}

// MarkColors sets the colors rows with a Mark are drawn in, by mark.
func (l list) MarkColors(colors map[rune]int) list {
	l.marks = colors
	return l
}

// Highlight marks item i as the current one; -1 clears it.
func (l list) Highlight(i int) list {
	l.hi = i
	return l
}

func (l list) maxTop() int { return max(len(l.items)-l.rows, 0) }

// reveal scrolls the least that shows the selection.
func (l list) reveal() list {
	if l.sel < l.top {
		l.top = l.sel
	}
	if l.rows > 0 && l.sel >= l.top+l.rows {
		l.top = l.sel - l.rows + 1
	}
	l.top = clamp(l.top, 0, l.maxTop())
	return l
}

func clamp(v, lo, hi int) int {
	return max(lo, min(v, max(hi, lo)))
}

// View draws the window as exactly rows lines of exactly width cells, padded
// with spaces. With color the selected row is reversed and the highlighted one
// bold; without, the markers alone tell them apart.
func (l list) View(width, rows int, color bool) []string {
	if width <= 0 || rows <= 0 {
		return nil
	}
	out := make([]string, rows)
	if len(l.items) == 0 {
		out[0] = padCells("  (empty)", width)
		for i := 1; i < rows; i++ {
			out[i] = padCells("", width)
		}
		return out
	}
	for r := range out {
		i := l.top + r
		if i >= len(l.items) {
			out[r] = padCells("", width)
			continue
		}
		it := l.items[i]
		mark := []byte("  ")
		if i == l.sel {
			mark[0] = '>'
		}
		if i == l.hi {
			mark[1] = '*'
		}
		text := it.label(true)
		if l.numbers {
			text = fmt.Sprintf("%*d %s", l.numberCells()-1, max(i-l.sel, l.sel-i), text)
		}
		if cellWidth(string(mark)+text) > width {
			// A narrow row keeps the title: the time is what goes first.
			text = it.label(false)
			if l.numbers {
				text = fmt.Sprintf("%*d %s", l.numberCells()-1, max(i-l.sel, l.sel-i), text)
			}
		}
		line := padCells(cond.Truncate(string(mark)+text, width, ellipsis), width)
		if color {
			style := lipgloss.NewStyle()
			if c, ok := l.marks[it.Mark]; ok && it.Mark != 0 {
				style = style.Foreground(lipgloss.Color(strconv.Itoa(c)))
			}
			switch {
			case i == l.sel:
				style = style.Reverse(true)
			case i == l.hi:
				style = style.Bold(true)
			}
			if l.numbers {
				// The row's own style must run across the number, so each part carries it.
				numberColor := l.numberColor
				if i == l.sel {
					numberColor = l.currentColor
				}
				numEnd := min(listMarkCells+l.numberCells()-1, len(line))
				markEnd := min(listMarkCells, numEnd)
				line = style.Render(line[:markEnd]) +
					style.Foreground(lipgloss.Color(strconv.Itoa(numberColor))).Render(line[markEnd:numEnd]) +
					style.Render(line[numEnd:])
			} else {
				line = style.Render(line)
			}
		}
		out[r] = line
	}
	return out
}

// padCells cuts s to width cells and pads it with spaces to exactly width.
func padCells(s string, width int) string {
	s = cond.Truncate(s, width, "")
	return s + strings.Repeat(" ", max(width-cellWidth(s), 0))
}
