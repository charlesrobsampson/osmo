package tui

import (
	"fmt"
	"slices"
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
	for _, pane := range []layout.Slot{tr, st} {
		m := rowModel(t, rows)
		m, _ = command(t, m, fmt.Sprintf("resize %s width +500", pane))
		if got, other := rectOf(m, pane), rectOf(m, map[layout.Slot]layout.Slot{tr: st, st: tr}[pane]); got.W+other.W != m.width || other.W < 1 {
			t.Errorf("%s %d and the other %d on a %d screen after +500", pane, got.W, other.W, m.width)
		}
		m, _ = command(t, m, fmt.Sprintf("resize %s width -500", pane))
		if got := rectOf(m, pane); got.W < 1 {
			t.Errorf("%s %d wide after -500", pane, got.W)
		}
		assertScreenIntact(t, m)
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
