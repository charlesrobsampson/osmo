package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// foldDoc nests like this: A (A1 (A1x), A2), B (B1, B2), C.
const foldDoc = "# A\n\na words.\n\n## A1\n\none two.\n\n### A1x\n\ndeep.\n\n## A2\n\nthree.\n\n# B\n\nb words.\n\n## B1\n\nfour.\n\n## B2\n\nfive.\n\n# C\n\nlast.\n"

// treeView is the tree column of the screen, a row each.
func treeView(m Model) []string {
	var out []string
	for i, line := range strings.Split(m.Render(), "\n") {
		cut, _, ok := strings.Cut(line, "|")
		if cut = strings.TrimRight(cut, " "); ok && i > 0 && cut != "" {
			out = append(out, cut)
		}
	}
	return out
}

func foldModelWith(t *testing.T, opts Options) (Model, *timing.Engine) {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(foldDoc))
	if err != nil {
		t.Fatal(err)
	}
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	opts.Clock = clk
	e := timing.New(d, cfg, clk)
	m, _ := send(t, New(d, e, opts), tea.WindowSizeMsg{Width: 80, Height: 20})
	return m, e
}

// foldModel is the nested sample with the tree open and holding the keys.
func foldModel(t *testing.T) (Model, *timing.Engine) {
	m, e := foldModelWith(t, Options{})
	return tkey(t, m, "t"), e
}

// seekTo puts the reader on the heading with this title.
func seekTo(t *testing.T, m Model, e *timing.Engine, title string) {
	t.Helper()
	for i := range m.doc.HeadingCount() {
		if h, _ := m.doc.Heading(i); h.Title == title {
			e.Seek(h.Pos)
			return
		}
	}
	t.Fatalf("no heading %q", title)
}

func TestFoldKeysChangeTheTree(t *testing.T) {
	expanded := []string{">*- - A", "  -- - A1", "  ---   A1x", "  --   A2", "  - - B", "  --   B1", "  --   B2", "  -   C"}
	tests := []struct {
		name string
		keys string
		want []string
	}{
		{"nothing pressed shows every section", "", expanded},
		{"zc collapses the section and sizes it", "zc", []string{">*- + A (10 words)", "  - - B", "  --   B1", "  --   B2", "  -   C"}},
		{"za toggles", "za", []string{">*- + A (10 words)", "  - - B", "  --   B1", "  --   B2", "  -   C"}},
		{"za twice restores", "zaza", expanded},
		{"zo expands again", "zczo", expanded},
		{"zo on an expanded section does nothing", "zo", expanded},
		{"- folds in the tree", "-", []string{">*- + A (10 words)", "  - - B", "  --   B1", "  --   B2", "  -   C"}},
		{"- twice restores", "--", expanded},
		{"zM collapses every section", "zM", []string{">*- + A (10 words)", "  - + B (7 words)", "  -   C"}},
		{"zR expands every section", "zMzR", expanded},
		{"zo opens one level only", "zMzo", []string{">*- - A", "  -- + A1 (5 words)", "  --   A2", "  - + B (7 words)", "  -   C"}},
		{"zc on a section without sub-sections closes the one above, and the selection follows", "jjzc", []string{" *- - A", "> -- + A1 (5 words)", "  --   A2", "  - - B", "  --   B1", "  --   B2", "  -   C"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := foldModel(t)
			m, _ = typeKeys(t, m, tt.keys)
			if got := treeView(m); !slices.Equal(got, tt.want) {
				t.Errorf("after %q the tree is\n%s\nwant\n%s", tt.keys, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestFoldMarkersUseGlyphsWithColor(t *testing.T) {
	m, _ := foldModelWith(t, Options{Color: true})
	m = tkey(t, m, "t")
	for _, want := range []string{"▾ A", "▾ A1", "▾ B"} {
		if !strings.Contains(m.Render(), want) {
			t.Errorf("%q missing from\n%s", want, m.Render())
		}
	}
	m, _ = typeKeys(t, m, "zM")
	for _, want := range []string{"▸ A (10 words)", "▸ B (7 words)"} {
		if !strings.Contains(m.Render(), want) {
			t.Errorf("%q missing from\n%s", want, m.Render())
		}
	}
}

func TestFoldKeysActOnTheReadersSectionWhenTheReaderHasTheKeys(t *testing.T) {
	m, e := foldModel(t)
	seekTo(t, m, e, "A1x")
	m = tkey(t, m, "t") // the keys go back to the reader
	m, _ = typeKeys(t, m, "zc")
	want := []string{"  - - A", ">*-- + A1 (5 words)", "  --   A2", "  - - B", "  --   B1", "  --   B2", "  -   C"}
	if got := treeView(m); !slices.Equal(got, want) {
		t.Errorf("tree is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	m, _ = typeKeys(t, m, "zo")
	if got := treeView(m); !strings.Contains(strings.Join(got, "\n"), "*--- ") {
		t.Errorf("zo did not show A1x again:\n%s", strings.Join(got, "\n"))
	}
}

// pages reads the same words whatever is folded: the tree is the only thing
// that changes.
func TestFoldingNeverChangesWhatIsRead(t *testing.T) {
	steps := []string{"l", "l", "e", "e", "l", "w", "e", "e", "e", "w", "G", "g", "g"}
	for _, mode := range modeNames {
		t.Run(mode, func(t *testing.T) {
			plain, pe := foldModelWith(t, Options{Mode: mode})
			folded, fe := foldModelWith(t, Options{Mode: mode})
			folded, _ = typeKeys(t, folded, "zM")
			for i, key := range append([]string{""}, steps...) {
				if key != "" {
					plain, _ = typeKeys(t, plain, key)
					folded, _ = typeKeys(t, folded, key)
				}
				if pe.Pos() != fe.Pos() || plain.Render() != folded.Render() {
					t.Fatalf("step %d (%q): position %d vs %d\n%s\nvs\n%s", i, key, pe.Pos(), fe.Pos(), plain.Render(), folded.Render())
				}
			}
		})
	}
}

func TestFoldingKeepsTheCounts(t *testing.T) {
	plain, _ := foldModelWith(t, Options{})
	folded, _ := foldModelWith(t, Options{})
	folded, _ = typeKeys(t, folded, "zM")
	plain, folded = tkey(t, plain, "i"), tkey(t, folded, "i")
	if plain.Render() != folded.Render() {
		t.Errorf("stats differ:\n%s\nvs\n%s", plain.Render(), folded.Render())
	}
}

func TestJumpIntoACollapsedSectionOpensIt(t *testing.T) {
	tests := []struct {
		name string
		keys string
		want []string // rows that must show afterwards
	}{
		{"heading next from the collapsed section into its own sub-section stays collapsed", "e", []string{">*- + A (10 words)", "  - + B (7 words)"}},
		{"and on into a sub-sub-section", "ee", []string{">*- + A (10 words)", "  - + B (7 words)"}},
		{"and back", "eew", []string{">*- + A (10 words)", "  - + B (7 words)"}},
		{"from outside, several headings back", "G5w", []string{"  - - A", "  -- + A1 (5 words)", ">*--   A2", "  - + B (7 words)"}},
		{"percent", "70%", []string{"  - + A (10 words)", "  - - B", ">*--   B1", "  --   B2"}},
		{"search", "/four\n", []string{"  - + A (10 words)", "  - - B", ">*--   B1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := foldModel(t)
			m, _ = typeKeys(t, m, "zM")
			m = tkey(t, m, "t") // the keys go to the reader
			for _, k := range strings.Split(strings.ReplaceAll(tt.keys, "\n", "\x00"), "") {
				if k == "\x00" {
					m = tkey(t, m, "enter")
					continue
				}
				m, _ = typeKeys(t, m, k)
			}
			if tt.name == "search" {
				m = tkey(t, m, "t") // keep the new place; the tree takes its column back
			}
			got := treeView(m)
			for _, want := range tt.want {
				if !slices.Contains(got, want) {
					t.Errorf("%q missing from\n%s", want, strings.Join(got, "\n"))
				}
			}
		})
	}
}

func TestSiblingsHaveTheSameLevel(t *testing.T) {
	d, err := doc.ParseMarkdown(strings.NewReader("# A\n\n### X\n\nx.\n\n## Y\n\ny.\n\n### Z\n\nz.\n"))
	if err != nil {
		t.Fatal(err)
	}
	m := New(d, timing.New(d, timing.DefaultConfig(), timing.NewFakeClock()), Options{})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	m.engine.Seek(1)
	m, _ = typeKeys(t, m, "}")
	if got := m.headingAt(m.engine.Pos()); got != "X" || !strings.Contains(message(m), "no next section at this level") {
		t.Errorf("} from X reached %q, said %q: Y is one level up", got, message(m))
	}
}

func TestReadingOnInsideACollapsedSectionKeepsItCollapsed(t *testing.T) {
	m, e := foldModel(t)
	m, _ = typeKeys(t, m, "zM")
	m = tkey(t, m, "t")
	for range 6 { // the words of A and A1 run on under the collapsed A
		e.Seek(e.Pos() + 1)
		m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	}
	want := []string{">*- + A (10 words)", "  - + B (7 words)", "  -   C"}
	if got := treeView(m); !slices.Equal(got, want) {
		t.Errorf("tree is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestEnterOnACollapsedSectionReadsFromItsHeading(t *testing.T) {
	m, e := foldModel(t)
	m, _ = typeKeys(t, m, "zMj")
	m = tkey(t, m, "enter")
	if got := m.headingAt(e.Pos()); got != "B" {
		t.Errorf("reading from %q, want B", got)
	}
}

func TestCollapsedSectionsAreSavedWithThePlaceAndComeBack(t *testing.T) {
	var saved state.Marks
	opts := Options{SaveMarks: func(m state.Marks) error { saved = m; return nil }}
	m, _ := foldModelWith(t, opts)
	m = tkey(t, m, "t")
	m, _ = typeKeys(t, m, "zcjzc") // A, then B, which is the next row
	m, _ = typeKeys(t, m, "q")
	if len(saved.Folds) != 2 {
		t.Fatalf("saved folds %v, want the two headings' positions", saved.Folds)
	}
	opts.Marks = saved
	back, _ := foldModelWith(t, opts)
	back = tkey(t, back, "t")
	want := []string{">*- + A (10 words)", "  - + B (7 words)", "  -   C"}
	if got := treeView(back); !slices.Equal(got, want) {
		t.Errorf("tree after loading is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSavedFoldOfASectionThatLostItsSubSectionsIsIgnored(t *testing.T) {
	m, _ := foldModelWith(t, Options{Marks: state.Marks{Folds: []int{0, 16, 999}}}) // A, then C's heading: no sub-sections
	m = tkey(t, m, "t")
	got := strings.Join(treeView(m), "\n")
	if !strings.Contains(got, "+ A (10 words)") || strings.Contains(got, "+ C") {
		t.Errorf("tree is\n%s", got)
	}
}

func TestSectionJumps(t *testing.T) {
	const (
		noParent = "no parent: this is a top section"
		noNext   = "no next section at this level"
		noPrev   = "no previous section at this level"
		noUp     = "no next section at the parent's level"
		noDown   = "no previous section at the parent's level"
	)
	tests := []struct {
		from, keys string
		want       string // the section reached, or the message said
	}{
		{"A1", "gu", "A"},
		{"A1x", "gu", "A1"},
		{"A", "gu", noParent},
		{"A1", "}", "A2"},
		{"A2", "{", "A1"},
		{"A1", "{", noPrev},
		{"A2", "}", noNext},
		{"A1x", "}", noNext},
		{"A", "}", "B"},
		{"B", "}", "C"},
		{"A", "2}", "C"},
		{"A", "9}", "C"},
		{"C", "{", "B"},
		{"C", "2{", "A"},
		{"A", "{", noPrev},
		{"C", "}", noNext},
		{"A1", "g}", "B"},
		{"A2", "g}", "B"},
		{"A1x", "g}", "A2"},
		{"B1", "g}", "C"},
		{"B2", "g{", "A"},
		{"A2", "g{", noDown},
		{"C", "g}", noUp},
		{"C", "g{", noDown},
		{"A", "g}", noUp},
		{"B1", "2}", "B2"},
	}
	for _, tt := range tests {
		t.Run(tt.from+" "+tt.keys, func(t *testing.T) {
			m, e := foldModelWith(t, Options{})
			seekTo(t, m, e, tt.from)
			start := e.Pos()
			m, _ = typeKeys(t, m, strings.ReplaceAll(tt.keys, " ", ""))
			if strings.HasPrefix(tt.want, "no ") {
				if e.Pos() != start || !strings.Contains(message(m), tt.want) {
					t.Errorf("moved to %q, said %q; want to stay and say %q", m.headingAt(e.Pos()), message(m), tt.want)
				}
				return
			}
			if got := m.headingAt(e.Pos()); got != tt.want {
				t.Errorf("from %s, %s reached %q, want %q", tt.from, tt.keys, got, tt.want)
			}
		})
	}
}

func TestSectionJumpsInTheTreeMoveTheSelection(t *testing.T) {
	tests := []struct {
		down, keys, want string
	}{
		{"jj", "gu", "A1"},
		{"j", "}", "A2"},
		{"j", "g}", "B"},
		{"jjjjj", "g{", "A"},
		{"jjjj", "{", "A"},
		{"jjjj", "}", "C"},
	}
	for _, tt := range tests {
		t.Run(tt.down+" "+tt.keys, func(t *testing.T) {
			m, e := foldModel(t)
			m, _ = typeKeys(t, m, tt.down+tt.keys)
			var selected string
			for _, row := range treeView(m) {
				if strings.HasPrefix(row, ">") {
					selected = strings.TrimLeft(row[2:], "-+ ")
				}
			}
			if selected != tt.want {
				t.Errorf("selected %q, want %q", selected, tt.want)
			}
			if got := m.headingAt(e.Pos()); got != "A" {
				t.Errorf("the reader moved to %q: the tree only moves its selection", got)
			}
		})
	}
	m, _ := foldModel(t)
	m, _ = typeKeys(t, m, "gu")
	if !strings.Contains(message(m), "no parent") {
		t.Errorf("message %q", message(m))
	}
}

func TestSectionJumpsInADocumentWithoutHeadings(t *testing.T) {
	m, _, _ := newTest(t, "just words here\n\nand more\n")
	m, _ = typeKeys(t, m, "}")
	if !strings.Contains(message(m), "no section") {
		t.Errorf("message %q", message(m))
	}
}

func TestFoldAndJumpKeysCanBeRebound(t *testing.T) {
	km := keys.Home()
	for _, seq := range []string{"}", "z a"} {
		delete(km, seq)
	}
	km["J"], km["Z"] = keys.HeadingSiblingNext, keys.FoldToggle
	m, e := foldModelWith(t, Options{})
	m = m.WithKeymap(km)
	seekTo(t, m, e, "A1")
	m, _ = typeKeys(t, m, "}")
	if got := m.headingAt(e.Pos()); got != "A1" {
		t.Errorf("} still moves, to %q", got)
	}
	m, _ = typeKeys(t, m, "J")
	if got := m.headingAt(e.Pos()); got != "A2" {
		t.Errorf("J reached %q, want A2", got)
	}
	m = tkey(t, m, "t")
	m, _ = typeKeys(t, m, "Z")
	if !strings.Contains(strings.Join(treeView(m), "\n"), "+ A") {
		t.Errorf("Z did not fold:\n%s", strings.Join(treeView(m), "\n"))
	}
}

func TestConversationTurnsFoldAndJump(t *testing.T) {
	s := newFollow(t, "=== user ===\nFix it\n=== agent ===\nDone.\n\n## Plan\n\nstep one\n\n## Risks\n\nnone\n=== user ===\nThanks\n", Options{})
	s.m = resize(t, s.m, 80, 20)
	s.key("t")
	want := []string{">*-   user", "  - - agent", "  ---   Plan", "  ---   Risks", "  -   user"}
	if got := treeView(s.m); !slices.Equal(got, want) {
		t.Fatalf("tree is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	s.key("zM")
	want = []string{">*-   user", "  - + agent (6 words)", "  -   user"}
	if got := treeView(s.m); !slices.Equal(got, want) {
		t.Errorf("tree after zM is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	s.key("zR")
	s.key("j")
	s.key("}") // from the agent turn to the next turn
	if row := strings.Join(treeView(s.m), "\n"); !strings.Contains(row, "> -   user") {
		t.Errorf("the selection did not reach the last turn:\n%s", row)
	}
	s.key("gu")
	if !strings.Contains(message(s.m), "no parent") {
		t.Errorf("message %q", message(s.m))
	}
}
