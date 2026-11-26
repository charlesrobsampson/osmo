package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const statsText = "# One\n\nalpha beta gamma delta.\n\n```\ncode\n```\n\n## Two is a rather long title\n\nepsilon zeta.\n\n```\nmore\n```\n\neta theta.\n"

const statsTestRows = 12

// bar is the row a bar of width cells draws with done of total.
func bar(width, done, total int) string {
	filled := 0
	if total > 0 {
		filled = width * done / total
	}
	return strings.Repeat("=", filled) + strings.Repeat("-", width-filled)
}

func statsRows(m Model, width int) []string {
	rows := m.statsSlot(width, statsTestRows)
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
		{"start, two blocks ahead", "", []string{"word  1 / 15", "read  ~0%", "speed 60 wpm", "left  0:25 + 2 blocks"}},
		{"second section, two blocks ahead", "ll", []string{"word  6 / 15", "read  ~33%", "speed 60 wpm", "left  0:16 + 2 blocks"}},
		{"one block ahead", "lll", []string{"word  12 / 15", "read  ~73%", "speed 60 wpm", "left  0:08 + 1 block"}},
		{"no blocks left", "lllll", []string{"word  15 / 15", "read  93%", "speed 60 wpm", "left  0:03"}},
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
	if got := statsRows(m, 20)[6]; got != "Two is a rather lo…" {
		t.Errorf("title row = %q", got)
	}
}

func TestStatsTabbedSlot(t *testing.T) {
	m, _, _ := newTestMD(t, statsText)
	m = toPreset(t, resize(t, m, 100, 24), "dash")
	if got := m.Render(); !strings.Contains(got, "[Stats]") || !strings.Contains(got, "left  0:25 + 2 blocks") {
		t.Fatalf("dash does not open on the stats tab:\n%s", got)
	}
	m, _ = send(t, m, press('K'))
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
	if rows := statsRows(m, 40); rows[4] != bar(39, 0, 4) || rows[5] != "" {
		t.Errorf("rows 4-5 = %q, %q, want the document bar alone", rows[4], rows[5])
	}
	for _, bad := range []string{"part", "~", "block", "sect"} {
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
	if got[4] != bar(39, 0, 4) || got[5] != "" {
		t.Errorf("rows 4-5 = %q, %q, want the document bar alone", got[4], got[5])
	}
}

func TestStatsNeverWiderThanPane(t *testing.T) {
	for _, keys := range []string{"", "lll", "lllll"} {
		for w := 1; w <= 40; w++ {
			m, _, _ := newTestMD(t, statsText)
			m, _ = typeKeys(t, m, keys)
			for i, row := range m.statsSlot(w, statsTestRows) {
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
				fmt.Fprintf(&b, "%s @%d keys %q\n%s\n", d.name, w, keys, strings.Join(m.statsSlot(w, statsTestRows), "\n"))
			}
		}
	}
	golden(t, "testdata/stats.golden", b.String())
}

// The section rows sit after the document bar: number, title, words, time, bar.
func TestStatsSectionBlock(t *testing.T) {
	tests := []struct {
		name        string
		keys        string
		part, title string
		words       string
		secDone     int
		secTotal    int
		docDone     int
	}{
		{"first section", "", "part  1 / 2", "One", "words 1 / 5", 0, 5, 0},
		{"second section starts", "ll", "part  2 / 2", "Two is a rather long title", "words 1 / 10", 0, 10, 5},
		{"inside second section", "lll", "part  2 / 2", "Two is a rather long title", "words 7 / 10", 6, 10, 11},
		{"last word", "lllll", "part  2 / 2", "Two is a rather long title", "words 10 / 10", 9, 10, 14},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, _, _ := newTestMD(t, statsText)
			m, _ = typeKeys(t, m, tc.keys)
			got := statsRows(m, 40)
			want := map[int]string{
				4: bar(39, tc.docDone, 15), 5: tc.part, 6: tc.title, 7: tc.words, 9: bar(39, tc.secDone, tc.secTotal),
			}
			for i, w := range want {
				if got[i] != w {
					t.Errorf("row %d = %q, want %q\n%s", i, got[i], w, strings.Join(got, "\n"))
				}
			}
			if !strings.HasPrefix(got[8], "time  ") {
				t.Errorf("row 8 = %q, want the section time", got[8])
			}
		})
	}
}

// In the last section nothing lies beyond it, so its time is the document's.
func TestStatsLastSectionTimeIsDocumentTime(t *testing.T) {
	m, _, _ := newTestMD(t, statsText)
	m, _ = typeKeys(t, m, "lll")
	got := statsRows(m, 40)
	if want := strings.Replace(got[3], "left  ", "time  ", 1); got[8] != want {
		t.Errorf("section time %q, document time %q", got[8], got[3])
	}
}

func TestStatsSectionTimeCountsOnlyItsOwnBlocks(t *testing.T) {
	m, _, _ := newTestMD(t, statsText)
	if got := statsRows(m, 40)[8]; strings.Contains(got, "block") {
		t.Errorf("first section holds no block, time row = %q", got)
	}
}

func TestStatsBarsAtTheEnds(t *testing.T) {
	m, e, _ := newTestMD(t, statsText)
	got := statsRows(m, 12)
	if got[4] != strings.Repeat("-", 11) || got[9] != strings.Repeat("-", 11) {
		t.Errorf("bars at the start: %q, %q", got[4], got[9])
	}
	e.Seek(15)
	got = statsRows(m, 12)
	if got[4] != strings.Repeat("=", 11) || got[9] != strings.Repeat("=", 11) {
		t.Errorf("bars at the end: %q, %q\n%s", got[4], got[9], strings.Join(got, "\n"))
	}
}

func TestStatsPlainTextBarAtTheEnds(t *testing.T) {
	m, e, _ := newTest(t, "one two three four")
	if got := statsRows(m, 12)[4]; got != strings.Repeat("-", 11) {
		t.Errorf("start bar %q", got)
	}
	e.Seek(4)
	if got := statsRows(m, 12)[4]; got != strings.Repeat("=", 11) {
		t.Errorf("end bar %q", got)
	}
}

func TestStatsSectionsWithFewWords(t *testing.T) {
	tests := []struct {
		name, text string
		pos        int
		want       []string
		done, of   int
	}{
		{"consecutive headings, first", "# A\n# B\nword", 0, []string{"part  1 / 2", "A", "words 1 / 1"}, 0, 1},
		{"consecutive headings, second", "# A\n# B\nword", 1, []string{"part  2 / 2", "B", "words 1 / 2"}, 0, 2},
		{"trailing heading without words", "# A\n\nword\n\n# B\n", 1, []string{"part  1 / 2", "A", "words 2 / 2"}, 1, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, e, _ := newTestMD(t, tc.text)
			e.Seek(tc.pos)
			got := statsRows(m, 40)
			if want := bar(39, tc.done, tc.of); got[9] != want {
				t.Errorf("section bar = %q, want %q", got[9], want)
			}
			for i, w := range tc.want {
				if got[5+i] != w {
					t.Errorf("row %d = %q, want %q\n%s", 5+i, got[5+i], w, strings.Join(got, "\n"))
				}
			}
		})
	}
}
