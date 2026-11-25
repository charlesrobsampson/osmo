package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// Words: Intro0 words1 here.2 | One3 alpha4 beta5 | Two6 gamma7 delta8 | Three9 epsilon10
// Headings start at 3, 6 and 9.
const sections = `Intro words here.

# One
alpha beta

## Two
gamma delta

# Three
epsilon
`

type jump struct{ from, to int }

// newJumpTest is newTestDoc with a recorder for the large jumps.
func newJumpTest(t *testing.T, d *doc.Document) (Model, *timing.Engine, *[]jump) {
	t.Helper()
	var jumps []jump
	clk := timing.NewFakeClock()
	e := timing.New(d, timing.DefaultConfig(), clk)
	m := New(d, e, Options{Clock: clk, Jump: func(from, to int) { jumps = append(jumps, jump{from, to}) }})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 9})
	return next.(Model), e, &jumps
}

func parseMD(t *testing.T, text string) *doc.Document {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestHeadingJumps(t *testing.T) {
	tests := []struct {
		name  string
		start int
		keys  string
		want  int
	}{
		{"w from the body goes to its heading", 5, "w", 3},
		{"w on a heading goes to the one before", 6, "w", 3},
		{"w twice", 10, "ww", 6},
		{"w before the first heading stays", 1, "w", 1},
		{"w on the first heading stays", 3, "w", 3},
		{"e from the start", 0, "e", 3},
		{"e from a body", 4, "e", 6},
		{"e on a heading goes to the next", 6, "e", 9},
		{"e after the last heading stays", 10, "e", 10},
		{"e then w comes back", 4, "ew", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e, _ := newJumpTest(t, parseMD(t, sections))
			e.Seek(tt.start)
			typeKeys(t, m, tt.keys)
			if e.Pos() != tt.want {
				t.Errorf("pos %d after %q from %d, want %d", e.Pos(), tt.keys, tt.start, tt.want)
			}
		})
	}
}

func TestHeadingJumpsWithoutHeadings(t *testing.T) {
	d, err := doc.ParseText(strings.NewReader("a b c d e f"))
	if err != nil {
		t.Fatal(err)
	}
	m, e, jumps := newJumpTest(t, d)
	e.Seek(2)
	typeKeys(t, m, "we")
	if e.Pos() != 2 || len(*jumps) != 0 {
		t.Errorf("pos %d, jumps %v; want to stay at 2 with none recorded", e.Pos(), *jumps)
	}
}

func TestPercentJumps(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		start int
		keys  string
		want  int
	}{
		{"half of eleven", sections, 0, "50%", 5},
		{"half of ten", "a b c d e f g h i j", 0, "50%", 5},
		{"one percent is the start", sections, 7, "1%", 0},
		{"a hundred is the last word", sections, 0, "100%", 10},
		{"over a hundred clamps", sections, 0, "150%", 10},
		{"a huge count clamps", sections, 0, "99999999999999999999%", 10},
		{"without a count stays", sections, 4, "%", 4},
		{"the count is used once", sections, 0, "50%%", 5},
		{"a count with another key is dropped", sections, 0, "50x%", 0},
		{"empty document", "", 0, "50%", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e, _ := newJumpTest(t, parseMD(t, tt.text))
			e.Seek(tt.start)
			typeKeys(t, m, tt.keys)
			if e.Pos() != tt.want {
				t.Errorf("pos %d after %q, want %d", e.Pos(), tt.keys, tt.want)
			}
		})
	}
}

func TestLargeJumpsAreRecorded(t *testing.T) {
	tests := []struct {
		name  string
		start int
		keys  string
		want  []jump
	}{
		{"w", 5, "w", []jump{{5, 3}}},
		{"e", 4, "e", []jump{{4, 6}}},
		{"percent", 0, "50%", []jump{{0, 5}}},
		{"G", 2, "G", []jump{{2, 10}}},
		{"gg", 8, "gg", []jump{{8, 0}}},
		{"two jumps", 0, "eG", []jump{{0, 3}, {3, 10}}},
		{"a jump that stays", 1, "w", nil},
		{"G at the end", 10, "G", nil},
		{"sentence steps are small", 0, "lh", nil},
		{"word steps are small", 4, "j", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e, jumps := newJumpTest(t, parseMD(t, sections))
			e.Seek(tt.start)
			typeKeys(t, m, tt.keys)
			if len(*jumps) != len(tt.want) {
				t.Fatalf("jumps %v, want %v", *jumps, tt.want)
			}
			for i, j := range tt.want {
				if (*jumps)[i] != j {
					t.Errorf("jump %d = %v, want %v", i, (*jumps)[i], j)
				}
			}
		})
	}
}

func TestSectionJumpKeepsPlaying(t *testing.T) {
	m, e, _ := newJumpTest(t, parseMD(t, sections))
	m, _ = send(t, m, space)
	m, _ = send(t, m, press('e'))
	if !m.Playing() || e.Pos() != 3 {
		t.Errorf("playing %v pos %d, want playing at 3", m.Playing(), e.Pos())
	}
}

func TestStatusLineFollowsSectionJumps(t *testing.T) {
	m, _, _ := newJumpTest(t, parseMD(t, sections))
	for _, tt := range []struct{ keys, want string }{{"e", "One"}, {"e", "Two"}, {"w", "One"}, {"G", "Three"}} {
		m, _ = typeKeys(t, m, tt.keys)
		if lines := strings.Split(m.Render(), "\n"); !strings.Contains(lines[len(lines)-1], tt.want) {
			t.Errorf("after %q the status line is %q, want it to name %q", tt.keys, lines[len(lines)-1], tt.want)
		}
	}
}
