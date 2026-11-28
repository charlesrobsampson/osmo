package tui

import (
	"strconv"

	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/render"
)

// Theme is every color the reader draws, as 256-color numbers. Word alone may
// be -1, the terminal's own color. Bold, underline and reverse video are not
// colors and stay as they are drawn.
type Theme struct {
	Word, Pivot, Guide, Context, Status, Title, Keyword, String, Number, Comment, Frame int
	TreeNumbers, TreeNumberCurrent                                                      int
	Decision, Guess                                                                     int // turns that need a decision, said or guessed
}

// DefaultTheme is the theme of Options that leave Theme out.
func DefaultTheme() Theme {
	return Theme{
		Word: -1, Pivot: 1,
		Guide: 244, Context: 244, Status: 244, Title: 244, Comment: 244, Frame: 244,
		Keyword: 5, String: 2, Number: 6,
		TreeNumbers: 244, TreeNumberCurrent: 1,
		Decision: 3, Guess: 6,
	}
}

// foreground is the SGR parameters for a color, or "" for the terminal's own.
// The first sixteen use the classic codes, which every terminal knows and which
// follow the terminal's own palette.
func foreground(n int) string {
	switch {
	case n < 0:
		return ""
	case n < 8:
		return strconv.Itoa(30 + n)
	case n < 16:
		return strconv.Itoa(90 + n - 8)
	}
	return "38;5;" + strconv.Itoa(n)
}

// fg colors text in lipgloss styles, which the rest of the screen uses.
func fg(n int) lipgloss.Style {
	if n < 0 {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(strconv.Itoa(n)))
}

func (t Theme) readerStyle() render.Style {
	return render.Style{
		Word:    foreground(t.Word),
		Pivot:   "1;" + foreground(t.Pivot),
		Guide:   foreground(t.Guide),
		Context: foreground(t.Context),
	}
}
