package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

const (
	rd, tr, st, ky = layout.SlotReader, layout.SlotTree, layout.SlotStats, layout.SlotKeys
)

var widthRows = [][][]layout.Slot{
	{{tr, st}, {rd}, {ky}},
	{{st, tr}, {rd}, {ky}},
	{{st, ky}, {rd}, {tr}},
	{{ky, st}, {rd}, {tr}},
	{{tr, ky}, {rd}, {st}},
	{{tr, st, ky}, {rd}},
	{{ky, st, tr}, {rd}},
	{{st, ky, tr}, {rd}},
	{{tr, rd, st}, {ky}},
	{{rd, tr, st, ky}},
	{{tr, st, ky, rd}},
}

func rowModel(t *testing.T, rows [][]layout.Slot) Model {
	t.Helper()
	m := resize(t, cockpit(t), 160, 30)
	m.arrange = layout.Arrangement{Rows: rows}
	return m
}

func slotsRow(rows [][]layout.Slot, s layout.Slot) []layout.Slot {
	for _, r := range rows {
		for _, p := range r {
			if p == s {
				return r
			}
		}
	}
	return nil
}

func TestWidthKeysResizeEveryPaneInEveryRow(t *testing.T) {
	for _, rows := range widthRows {
		for _, s := range []layout.Slot{tr, st, ky} {
			row := slotsRow(rows, s)
			if len(row) < 2 {
				continue
			}
			// The last pane takes the rest of a row without the reader, so it trades cells with the pane before it.
			last := row[len(row)-1] == s && !slices.Contains(row, rd)
			other := s
			if last {
				other = row[len(row)-2]
			}
			for _, key := range []struct {
				keys  string
				delta int
			}{{">", 1}, {"<", -1}} {
				t.Run(fmt.Sprintf("%v %s %s", rows, s, key.keys), func(t *testing.T) {
					m := rowModel(t, rows)
					if key.delta < 0 {
						m = chord(t, focusing(m, s), ">>")
					}
					was, wasOther := rectOf(m, s), rectOf(m, other)
					m = chord(t, focusing(m, s), key.keys)
					if got := rectOf(m, s); got.W != was.W+key.delta {
						t.Errorf("%s is %d wide after ctrl-w %s, was %d: want %d", s, got.W, key.keys, was.W, was.W+key.delta)
					}
					if o := rectOf(m, other); last && o.W != wasOther.W-key.delta {
						t.Errorf("%s is %d wide, was %d: want %d", other, o.W, wasOther.W, wasOther.W-key.delta)
					}
					assertScreenIntact(t, m)
				})
			}
		}
	}
}

func TestWidthCommandInReaderlessRow(t *testing.T) {
	rows := [][]layout.Slot{{tr, st}, {rd}, {ky}}
	for _, pane := range []string{"tree", "stats"} {
		m := rowModel(t, rows)
		slot := map[string]layout.Slot{"tree": tr, "stats": st}[pane]
		was := rectOf(m, slot)
		m, _ = command(t, m, "resize "+pane+" width +3")
		if got := rectOf(m, slot); got.W != was.W+3 {
			t.Errorf("%s %d wide after width +3, was %d", pane, got.W, was.W)
		}
	}
}

func TestWidthLimitsInReaderlessRow(t *testing.T) {
	rows := [][]layout.Slot{{tr, st}, {rd}, {ky}}
	other := map[layout.Slot]layout.Slot{tr: st, st: tr}
	for _, pane := range []layout.Slot{tr, st} {
		for _, step := range []struct {
			name, msg string
			before    []string
			line      string
		}{
			{"widest", "is now", nil, "resize %s width +500"},
			{"already widest", "stays", []string{"resize %s width +500"}, "resize %s width +1"},
			{"narrowest", "is now", nil, "resize %s width -500"},
			{"already narrowest", "stays", []string{"resize %s width -500"}, "resize %s width -1"},
		} {
			t.Run(fmt.Sprintf("%s %s", pane, step.name), func(t *testing.T) {
				m := rowModel(t, rows)
				for _, line := range step.before {
					m, _ = command(t, m, fmt.Sprintf(line, pane))
				}
				m, _ = command(t, m, fmt.Sprintf(step.line, pane))
				if !strings.Contains(message(m), step.msg) {
					t.Errorf("status %q, want %q", message(m), step.msg)
				}
				got, rest := rectOf(m, pane), rectOf(m, other[pane])
				if got.W < paneMinCols || rest.W < paneMinCols || got.W+rest.W != m.width || got.Y != rest.Y {
					t.Errorf("%s %v and %s %v: want both drawn in one row filling %d", pane, got, other[pane], rest, m.width)
				}
				if rectOf(m, rd).Y <= got.Y {
					t.Errorf("reader %v is not below the row %v: the arrangement was lost", rectOf(m, rd), got)
				}
			})
		}
	}
}

func TestWidthOfReaderlessRowIsRestoredFromTheSavedArrangement(t *testing.T) {
	m := rowModel(t, [][]layout.Slot{{tr, st}, {rd}, {ky}})
	m, _ = command(t, m, "resize stats width +4")
	want := rectOf(m, st)
	saved := m.arrange.Clone()
	again := titled(t, 160, 30, Options{Preset: "cockpit", Arrangement: &saved})
	if got := rectOf(again, st); got != want {
		t.Errorf("stats %v after loading, was %v", got, want)
	}
}
