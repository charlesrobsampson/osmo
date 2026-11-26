package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

const (
	sep      = " · "
	ellipsis = "…"
)

// cond counts ambiguous-width characters as narrow, as internal/render does, so
// the status line and the word agree about widths.
var cond = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

func cellWidth(s string) int { return cond.StringWidth(s) }

// sectionRow is the first status row: the title of the section being read,
// cut with an ellipsis to width cells. It is blank before the first heading.
func sectionRow(heading string, width int) string {
	if width <= 0 {
		return ""
	}
	return cond.Truncate(heading, width, ellipsis)
}

// progressRow is the second status row: speed, progress and time left, the
// words' time then the blocks still to come. It is never wider than width
// cells; fields that do not fit are dropped from the right.
func progressRow(wpm, pct int, left time.Duration, blocks, width int) string {
	if width <= 0 {
		return ""
	}
	fields := []string{fmt.Sprintf("%d wpm", wpm), fmt.Sprintf("%d%%", pct), formatLeft(left) + blockCount(blocks) + " left"}
	line := strings.Join(fields, sep)
	for cellWidth(line) > width && len(fields) > 1 {
		fields = fields[:len(fields)-1]
		line = strings.Join(fields, sep)
	}
	return cond.Truncate(line, width, "")
}

// blockCount is the part of a time left that counts blocks: nothing for none.
func blockCount(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return " + 1 block"
	}
	return fmt.Sprintf(" + %d blocks", n)
}

// formatLeft shows a time as m:ss, or h:mm:ss from an hour up, rounding up to
// whole seconds so the display reaches 0:00 only when nothing is left.
func formatLeft(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int((d + time.Second - 1) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// percent is how far through the text pos is, from 0 to 100.
func percent(pos, n int) int {
	if n <= 0 || pos <= 0 {
		return 0
	}
	return min(pos*100/n, 100)
}
