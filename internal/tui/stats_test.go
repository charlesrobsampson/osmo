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

// Each step of "l" moves to the next sentence; the rows are literals so a
// change in how the pane counts shows up here.
func TestStatsRows(t *testing.T) {
	tests := []struct {
		name  string
		keys  string
		wantR []string
	}{
		{"start, two blocks ahead", "", []string{"word  1 / 15", "read  ~0%", "speed 60 wpm", "left  0:25 + 2 blocks", "part  1 / 2", "One"}},
		{"second section, two blocks ahead", "ll", []string{"word  6 / 15", "read  ~33%", "speed 60 wpm", "left  0:16 + 2 blocks", "part  2 / 2", "Two is a rather long title"}},
		{"one block ahead", "lll", []string{"word  12 / 15", "read  ~73%", "speed 60 wpm", "left  0:08 + 1 block", "part  2 / 2", "Two is a rather long title"}},
		{"no blocks left", "lllll", []string{"word  15 / 15", "read  93%", "speed 60 wpm", "left  0:03", "part  2 / 2", "Two is a rather long title"}},
	}
	for _, estimate := range []time.Duration{10 * time.Second, 100 * time.Second} {
		for _, tc := range tests {
			t.Run(fmt.Sprintf("%s, block estimate %s", tc.name, estimate), func(t *testing.T) {
				m, e, _ := newTestMD(t, statsText)
				cfg := e.Config()
				cfg.BlockEstimate = estimate
				e.SetConfig(cfg)
				m, _ = typeKeys(t, m, tc.keys)
				got := statsRows(m, 40)
				for i, want := range tc.wantR {
					if got[i] != want {
						t.Errorf("row %d = %q, want %q\n%s", i, got[i], want, strings.Join(got, "\n"))
					}
				}
			})
		}
	}
}

func TestStatsSpeedKeys(t *testing.T) {
	m, _, _ := newTestMD(t, statsText)
	for _, tc := range []struct{ keys, want string }{{"f", "speed 85 wpm"}, {"ss", "speed 35 wpm"}} {
		m, _ = typeKeys(t, m, tc.keys)
		if got := statsRows(m, 40)[2]; got != tc.want {
			t.Errorf("after %q the speed row is %q, want %q", tc.keys, got, tc.want)
		}
	}
}

func TestStatsLongTitleEndsInEllipsis(t *testing.T) {
	m, _, _ := newTestMD(t, statsText)
	m, _ = typeKeys(t, m, "ll")
	if got := statsRows(m, 20)[5]; got != "Two is a rather lo…" {
		t.Errorf("title row = %q", got)
	}
}

func TestStatsTabbedSlot(t *testing.T) {
	m, _, _ := newTestMD(t, statsText)
	m = toPreset(t, resize(t, m, 100, 24), "dash")
	if got := m.Render(); !strings.Contains(got, "[Stats]") || !strings.Contains(got, "left  0:25 + 2 blocks") {
		t.Fatalf("dash does not open on the stats tab:\n%s", got)
	}
	m, _ = send(t, m, press('?'))
	if got := m.Render(); strings.Contains(got, "left  0:25") || !strings.Contains(got, "[Keys]") {
		t.Fatalf("keys tab still shows the stats:\n%s", got)
	}
	m, _ = send(t, m, press('i'))
	if got := m.Render(); !strings.Contains(got, "[Stats]") || !strings.Contains(got, "read  ~0%") {
		t.Fatalf("i did not bring the stats tab back:\n%s", got)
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

func TestStatsBeforeFirstHeading(t *testing.T) {
	m, _, _ := newTestMD(t, "intro words here\n\n# Later\n\nbody\n")
	got := statsRows(m, 40)
	if got[4] != "part  0 / 1" || got[5] != "" {
		t.Errorf("rows 4-5 = %q, %q", got[4], got[5])
	}
}

func TestStatsNeverWiderThanPane(t *testing.T) {
	for _, keys := range []string{"", "lll", "lllll"} {
		for w := 1; w <= 40; w++ {
			m, _, _ := newTestMD(t, statsText)
			m, _ = typeKeys(t, m, keys)
			for i, row := range m.statsSlot(w, 8) {
				if cellWidth(row) != w {
					t.Fatalf("keys %q width %d row %d is %d cells: %q", keys, w, i, cellWidth(row), row)
				}
			}
		}
	}
}

func TestStatsGolden(t *testing.T) {
	docs := []struct {
		name, text string
		md         bool
		keys       []string
	}{
		{"markdown with code blocks", statsText, true, []string{"", "lll", "lllll"}},
		{"markdown with a table", "# Data\n\nbefore the table.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\nafter it.\n", true, []string{"", "ll", "lll"}},
		{"plain text", "one two three. four five six.", false, []string{"", "l", "ll"}},
		{"empty", "", false, []string{""}},
	}
	var b strings.Builder
	for _, d := range docs {
		for _, w := range []int{28, 20, 12} {
			for _, keys := range d.keys {
				m, _, _ := newTest(t, d.text)
				if d.md {
					m, _, _ = newTestMD(t, d.text)
				}
				m, _ = typeKeys(t, m, keys)
				fmt.Fprintf(&b, "%s @%d keys %q\n%s\n", d.name, w, keys, strings.Join(m.statsSlot(w, 8), "\n"))
			}
		}
	}
	golden(t, "testdata/stats.golden", b.String())
}
