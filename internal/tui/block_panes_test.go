package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

// stopsText has three blocks between words; every stop is at a block.
const stopsText = "# One\n\nalpha beta.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\ngamma delta.\n\n```go\nx := 1\n```\n\nepsilon zeta.\n\n```sh\nls\n```\n"

func TestPageReaderStopsAtEveryBlockWithPanes(t *testing.T) {
	trees := []struct {
		name        string
		open, focus bool
	}{{"tree closed", false, false}, {"tree open", true, false}, {"tree focused", true, true}}
	panes := []struct {
		name        string
		stats, keys bool
	}{{"no pane", false, false}, {"stats", true, false}, {"keys", false, true}, {"stats and keys", true, true}}
	steps := []struct {
		name string
		keys []string // what the reader presses at a stop to get past it
	}{
		{"space", []string{"space"}},
		{"enter then play", []string{"enter", "space"}},
		{"b esc space", []string{"b", "esc", "space"}},
		{"b space", []string{"b", "space"}},
	}
	for _, tr := range trees {
		for _, p := range panes {
			for _, st := range steps {
				t.Run(fmt.Sprintf("%s/%s/%s", tr.name, p.name, st.name), func(t *testing.T) {
					if tr.focus && st.keys[0] == "enter" {
						t.Skip("enter belongs to the tree while it has the keys; b opens the block first")
					}
					m := resize(t, newPageTest(t, stopsText), 70, 14)
					m.treeOpen, m.treeFocus, m.stats, m.keysOpen = tr.open, tr.focus, p.stats, p.keys
					m = resize(t, m, 70, 14)
					stops := 0
					m = key(t, m, space) // plays to the first stop
					for i := 0; i < 40; i++ {
						b, ok := m.blockStop()
						if !ok {
							break
						}
						if m.Playing() {
							t.Fatalf("playing at the %s block", b.Kind)
						}
						stops++
						pos := m.engine.Pos()
						for _, k := range st.keys {
							msg := press('x')
							switch k {
							case "space":
								msg = space
							case "b":
								msg = bKey
							case "enter":
								msg = enter
							case "esc":
								msg = escape
							}
							m = key(t, m, msg)
						}
						if m.Playing() {
							t.Fatalf("still playing after %v at pos %d", st.keys, pos)
						}
						if m.engine.Pos() == pos && st.keys[len(st.keys)-1] == "space" {
							if _, ok := m.blockStop(); ok {
								t.Fatalf("stuck at pos %d:\n%s", pos, m.Render())
							}
						}
						if _, ok := m.blockStop(); !ok {
							m = key(t, m, space)
						}
					}
					if stops != 3 {
						t.Errorf("stopped at %d blocks, want 3:\n%s", stops, strings.TrimSpace(m.Render()))
					}
				})
			}
		}
	}
}

func TestHoldReadingStopsAtEveryBlockInPage(t *testing.T) {
	trees := []struct {
		name string
		open bool
	}{{"tree closed", false}, {"tree open", true}}
	panes := []struct {
		name        string
		stats, keys bool
	}{{"no pane", false, false}, {"stats", true, false}, {"keys", false, true}}
	for _, protocol := range []bool{true, false} {
		for _, tr := range trees {
			for _, p := range panes {
				t.Run(fmt.Sprintf("protocol=%v/%s/%s", protocol, tr.name, p.name), func(t *testing.T) {
					m := resize(t, newPageTest(t, stopsText), 70, 14)
					m.treeOpen, m.stats, m.keysOpen = tr.open, p.stats, p.keys
					m = resize(t, m, 70, 14)
					clk := m.clock.(*timing.FakeClock)
					if protocol {
						m, _ = send(t, m, eventTypes)
					}
					m, cmd := send(t, m, press('j'))
					if !protocol {
						clk.Advance(400 * time.Millisecond) // the OS repeat delay
						m, cmd = send(t, m, press('j'))
					}
					for i := 0; i < 200 && cmd != nil; i++ {
						clk.Advance(time.Second)
						msg := cmd()
						m, _ = send(t, m, repeat('j'))
						m, cmd = send(t, m, msg)
						if _, ok := m.blockStop(); ok {
							break
						}
					}
					if _, ok := m.blockStop(); !ok {
						t.Fatalf("holding j read on past the block, at word %d:\n%s", m.engine.Pos(), m.Render())
					}
					at := m.engine.Pos()
					for i := 0; i < 5; i++ { // the key is still down
						clk.Advance(time.Second)
						m, _ = send(t, m, repeat('j')) // the pending tick keeps running beside the keys
						if cmd != nil {
							m, cmd = send(t, m, cmd())
						}
					}
					if m.engine.Pos() != at {
						t.Fatalf("held key moved on from the block: pos %d, want %d", m.engine.Pos(), at)
					}
					if protocol {
						m, _ = send(t, m, release('j'))
					} else {
						for i := 0; i < 100 && cmd != nil; i++ { // the bytes stop
							clk.Advance(20 * time.Millisecond)
							m, cmd = send(t, m, cmd())
						}
					}
					if m.engine.Pos() != at {
						t.Fatalf("pos %d after the key came up, want %d", m.engine.Pos(), at)
					}
					clk.Advance(time.Second)
					m, _ = send(t, m, press('j'))
					if m.engine.Pos() != at+1 {
						t.Errorf("a new press should step off the block: pos %d, want %d", m.engine.Pos(), at+1)
					}
				})
			}
		}
	}
}
