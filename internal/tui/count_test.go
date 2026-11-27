package tui

import (
	"strings"
	"testing"
)

// Sentences start at 0, 4, 8, 12, 16 and 20; the last word is 23.
const sixSentences = "One two three four. Five six seven eight. Nine ten eleven twelve. Alpha beta gamma delta. Echo foxtrot golf hotel. India juliet kilo lima."

func TestCountedMotions(t *testing.T) {
	tests := []struct {
		name string
		text string
		from int
		keys string
		want int
	}{
		// sections has headings at 3, 6 and 9.
		{"w from the end", sections, 10, "2w", 6},
		{"12w stops at the first heading", sections, 10, "12w", 3},
		{"e from the start", sections, 0, "2e", 6},
		{"3e", sections, 0, "3e", 9},
		{"12e stops at the last heading", sections, 1, "12e", 9},
		{"e past the last heading stays", sections, 10, "3e", 10},
		{"w before the first heading stays", sections, 1, "3w", 1},
		{"no count is one", sections, 0, "e", 3},
		{"zero is not a count", sections, 0, "0e", 3},
		{"two digits", sections, 0, "10e", 9},
		{"5l from the start", sixSentences, 0, "5l", 20},
		{"2l from the middle", sixSentences, 5, "2l", 12},
		{"5l near the end stops at the last word", sixSentences, 16, "5l", 23},
		{"2h from the middle", sixSentences, 12, "2h", 4},
		{"2h from inside a sentence goes to its start first", sixSentences, 14, "2h", 8},
		{"9h near the start stops at the first word", sixSentences, 6, "9h", 0},
		{"a count is used once", sixSentences, 0, "2ll", 12},
		{"an unbound key drops the count", sixSentences, 0, "3xl", 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e, _ := newTest(t, tt.text)
			if tt.text == sections {
				m, e, _ = newTestMD(t, tt.text)
			}
			e.Seek(tt.from)
			m = typed(t, m, tt.keys)
			if e.Pos() != tt.want {
				t.Errorf("%s from %d: at %d, want %d", tt.keys, tt.from, e.Pos(), tt.want)
			}
		})
	}
}

func TestCountedHeadingJumpIsOneTrailEntry(t *testing.T) {
	m, e, jumps := newJumpTest(t, parseMD(t, sections))
	m = typed(t, m, "3e")
	if e.Pos() != 9 || len(*jumps) != 1 || (*jumps)[0] != (jump{0, 9}) {
		t.Errorf("at %d, jumps %v", e.Pos(), *jumps)
	}
}

func TestPendingCountShowsAndEscClearsIt(t *testing.T) {
	m, e, _ := newTestMD(t, sections)
	m = typed(t, m, "12")
	if !strings.Contains(m.Render(), "count 12") {
		t.Errorf("no pending count on screen:\n%s", m.Render())
	}
	m, _ = send(t, m, escape)
	if strings.Contains(m.Render(), "count") {
		t.Errorf("count still shown after esc:\n%s", m.Render())
	}
	m = typed(t, m, "e")
	if e.Pos() != 3 {
		t.Errorf("e after a cleared count went to %d, want 3", e.Pos())
	}
}

func TestEscWithACountKeepsTheTreeOpen(t *testing.T) {
	m, _, _ := newTestMD(t, mdDoc)
	m = tsize(t, m, 80, 12)
	m = tkey(t, m, "t")
	m = tkey(t, m, "3")
	m = tkey(t, m, "esc")
	if !m.treeOpen {
		t.Error("esc with a count closed the tree")
	}
	m = tkey(t, m, "esc")
	if m.treeOpen {
		t.Error("esc without a count left the tree open")
	}
}

func TestDigitsKeepTheirOwnMeaning(t *testing.T) {
	t.Run("percent", func(t *testing.T) {
		m, e, _ := newTest(t, strings.Repeat("word ", 100))
		typed(t, m, "50%")
		if e.Pos() != 50 {
			t.Errorf("50%% went to %d", e.Pos())
		}
	})
	t.Run("marks name", func(t *testing.T) {
		m, e := newMarks(t, (&markStore{}).options("/x.md"))
		m = typed(t, m, "em5G,5")
		if e.Pos() != 3 {
			t.Errorf("mark 5 went to %d, want 3", e.Pos())
		}
	})
	t.Run("a count before a mark key is dropped", func(t *testing.T) {
		m, e := newMarks(t, (&markStore{}).options("/x.md"))
		m = typed(t, m, "e4maG,a")
		if e.Pos() != 3 {
			t.Errorf("mark a went to %d, want 3", e.Pos())
		}
	})
}

func TestCountInTree(t *testing.T) {
	tests := []struct {
		keys string
		want string
	}{
		{"3j", "Three"},
		{"9j", "Three"},
		{"j2k", "One"},
		{"9k", "One"},
		{"1", "One"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			m, _, _ := newTestMD(t, mdDoc)
			m = tsize(t, m, 80, 12)
			m = tkey(t, m, "t")
			for _, r := range tt.keys {
				m = tkey(t, m, string(r))
			}
			if it, _ := m.tree.Selected(); it.Text != tt.want {
				t.Errorf("%s selected %q, want %q", tt.keys, it.Text, tt.want)
			}
		})
	}
}

func TestCountInPeek(t *testing.T) {
	// sentences: The quick brown fox. 1, Jumped over zebra today. 2, Then it slept. 3
	tests := []struct {
		name string
		from string
		keys string
		want int
	}{
		{"2l", "The", "2l", 3},
		{"2h", "Then", "2h", 1},
		{"9l stops at the last sentence", "The", "9l", 8},
		{"9h stops at the first sentence", "Then", "9h", 0},
		{"no count is one", "The", "l", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestMD(t, peekText)
			m = seek(t, m, tt.from)
			m = typed(t, m, "d"+tt.keys)
			if m.peek.sent != tt.want {
				t.Errorf("%s: at sentence %d, want %d", tt.keys, m.peek.sent, tt.want)
			}
		})
	}
}

func TestCountInPeekScroll(t *testing.T) {
	m, _, _ := newTestMD(t, peekText)
	m = seek(t, m, "The")
	m = typed(t, m, "dd")
	one, _ := send(t, m, downKey)
	m = typed(t, m, "9")
	counted, _ := send(t, m, downKey)
	if counted.peek.line < one.peek.line {
		t.Errorf("9j scrolled to line %d, less than j's %d", counted.peek.line, one.peek.line)
	}
	if counted.matcher.Typed() != 0 {
		t.Error("count survived the scroll")
	}
}

func TestCountInSearchResults(t *testing.T) {
	// the cat matches are at 1, 4 and 11
	tests := []struct {
		keys string
		want int
	}{
		{"2n", 4},
		{"3n", 11},
		{"4n", 1},
		{"N", 4},
		{"2N", 1},
		{"n", 1},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			m, e, _ := newSearch(t, 80)
			m = typed(t, m, "/cat")
			m, _ = send(t, m, enter)
			e.Seek(0)
			if strings.HasSuffix(tt.keys, "N") {
				e.Seek(11)
			}
			m = typed(t, m, tt.keys)
			if e.Pos() != tt.want {
				t.Errorf("%s moved to %d, want %d", tt.keys, e.Pos(), tt.want)
			}
		})
	}
}

func TestCountWithAHoldKeyStillHolds(t *testing.T) {
	m, e, _ := newTest(t, eightWords)
	m, _ = send(t, m, eventTypes)
	m = typed(t, m, "5")
	m, _ = send(t, m, press('j'))
	if e.Pos() != 1 {
		t.Errorf("5j moved to %d, want the hold's single step to 1", e.Pos())
	}
	if strings.Contains(m.Render(), "count") {
		t.Error("count still pending after the hold key")
	}
}

func TestCountsFollowRebinding(t *testing.T) {
	m, e, _ := newTestMD(t, sections)
	km := m.keymap
	delete(km, "e")
	km["x"] = "heading_next"
	m = m.WithKeymap(km)
	m = typed(t, m, "2x")
	if e.Pos() != 6 {
		t.Errorf("2x moved to %d, want 6", e.Pos())
	}
}

func TestHelpMentionsCounts(t *testing.T) {
	m, _, _ := newTest(t, sections)
	if !strings.Contains(strings.Join(m.helpLines(), "\n"), "12w") {
		t.Error("the help does not mention counts")
	}
}
