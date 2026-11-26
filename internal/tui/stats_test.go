package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const statsText = "# One\n\nalpha beta gamma delta.\n\n```\ncode\n```\n\n## Two is a rather long title\n\nepsilon zeta.\n\n```\nmore\n```\n\neta theta.\n"

func statsRows(m Model, width int) []string {
	rows := m.statsSlot(width, 8)
	for i, r := range rows {
		rows[i] = strings.TrimRight(strings.TrimPrefix(r, "|"), " ")
	}
	return rows
}

func TestStatsRows(t *testing.T) {
	tests := []struct {
		name        string
		pos         int
		word, read  string
		blocks      string // what follows the words time
		part, title string
	}{
		{"start, blocks ahead", 0, "1 / 15", "~0%", " + 2 blocks", "1 / 2", "One"},
		{"one block ahead", 12, "13 / 15", "~80%", " + 1 block", "2 / 2", "Two is a rather long title"},
		{"no blocks left", 14, "15 / 15", "93%", "", "2 / 2", "Two is a rather long title"},
		{"end", 15, "15 / 15", "100%", "", "2 / 2", "Two is a rather long title"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, e, _ := newTestMD(t, statsText)
			e.Seek(tc.pos)
			left := e.Remaining(tc.pos)
			words := left.Time - time.Duration(left.Blocks)*e.Config().BlockEstimate
			want := []string{
				"word  " + tc.word, "read  " + tc.read, "speed 60 wpm",
				"left  " + formatLeft(words) + tc.blocks, "part  " + tc.part, tc.title,
			}
			got := statsRows(m, 40)
			for i, w := range want {
				if got[i] != w {
					t.Errorf("row %d = %q, want %q\n%s", i, got[i], w, strings.Join(got, "\n"))
				}
			}
		})
	}
}

func TestStatsPlainTextHasNoSectionOrBlocks(t *testing.T) {
	m, _, _ := newTest(t, "one two three four")
	got := strings.Join(statsRows(m, 40), "\n")
	for _, bad := range []string{"part", "~", "block"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q in stats of plain text:\n%s", bad, got)
		}
	}
}

func TestStatsEmptyDocument(t *testing.T) {
	m, _, _ := newTest(t, "")
	got := statsRows(m, 40)
	if got[0] != "word  0 / 0" || got[1] != "read  0%" {
		t.Errorf("empty document rows: %q", got[:2])
	}
}

func TestStatsFollowSpeed(t *testing.T) {
	m, e, _ := newTestMD(t, statsText)
	e.SetWPM(120)
	if got := statsRows(m, 40)[2]; got != "speed 120 wpm" {
		t.Errorf("speed row = %q", got)
	}
}

func TestStatsBeforeFirstHeading(t *testing.T) {
	m, _, _ := newTestMD(t, "intro words here\n\n# Later\n\nbody\n")
	got := statsRows(m, 40)
	if got[4] != "part  0 / 1" || got[5] != "" {
		t.Errorf("rows 4-5 = %q, %q", got[4], got[5])
	}
}

func TestStatsNeverWiderThanPane(t *testing.T) {
	for _, pos := range []int{0, 12, 15} {
		for w := 1; w <= 40; w++ {
			m, e, _ := newTestMD(t, statsText)
			e.Seek(pos)
			for i, row := range m.statsSlot(w, 8) {
				if cellWidth(row) != w {
					t.Fatalf("pos %d width %d row %d is %d cells: %q", pos, w, i, cellWidth(row), row)
				}
			}
		}
	}
}

func TestStatsGolden(t *testing.T) {
	var b strings.Builder
	for _, w := range []int{28, 20, 12} {
		for _, pos := range []int{0, 12, 14, 15} {
			m, e, _ := newTestMD(t, statsText)
			e.Seek(pos)
			fmt.Fprintf(&b, "@%d pos %d\n%s\n", w, pos, strings.Join(m.statsSlot(w, 8), "\n"))
		}
	}
	golden(t, "testdata/stats.golden", b.String())
}
