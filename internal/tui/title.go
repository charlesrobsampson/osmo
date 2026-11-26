package tui

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

// TitleMode says what the title row shows.
type TitleMode int

const (
	// TitleName shows Options.Title; it is the zero value, the default.
	TitleName TitleMode = iota
	// TitleNone leaves the row blank.
	TitleNone
)

// title is the title row: the name, cut at the start to fit, so the end of a
// long name, the part that tells files apart, stays.
func (m Model) title() string {
	if m.preset().QuietTitle || m.opts.TitleMode == TitleNone {
		return ""
	}
	// A file name may hold escape sequences or line breaks; on the terminal
	// they would act, not show.
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, m.opts.Title)
	if cellWidth(name) > m.width {
		runes := []rune(name)
		kept := 0
		for i := len(runes) - 1; i >= 0; i-- {
			if cellWidth(ellipsis)+cellWidth(string(runes[i:])) > m.width {
				break
			}
			kept = len(runes) - i
		}
		name = ellipsis + string(runes[len(runes)-kept:])
	}
	if m.opts.Color {
		return lipgloss.NewStyle().Faint(true).Render(name)
	}
	return name
}
