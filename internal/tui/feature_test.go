package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

func TestEveryBindingHasAHandler(t *testing.T) {
	for _, f := range keys.Registered() {
		for _, b := range f.Bindings {
			if _, ok := action(b.Action); !ok {
				t.Errorf("feature %q binds %q to %q, which nothing handles", f.Name, b.Seq, b.Action)
			}
		}
	}
}

func TestFeaturesAreRegisteredOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range features {
		if seen[f.name] {
			t.Errorf("feature %q registered twice", f.name)
		}
		seen[f.name] = true
	}
}

// addDummyFeature registers a feature added from this file alone: its own key, action,
// state, reader body and status heading, with no edit to any shared file.
func addDummyFeature(t *testing.T) {
	t.Helper()
	const bump keys.Action = "dummy_bump"
	t.Cleanup(keys.Register(keys.Feature{Name: "dummy", Bindings: []keys.Binding{{Seq: "x", Action: bump}}}))
	saved := slices.Clone(features)
	t.Cleanup(func() { features = saved })
	register(feature{
		name: "dummy",
		actions: map[keys.Action]func(*Model) tea.Cmd{
			bump: func(m *Model) tea.Cmd {
				setExt(m, "dummy", ext[int](*m, "dummy")+1)
				return nil
			},
		},
		body: func(m Model, rows, width int) ([]string, bool) {
			n := ext[int](m, "dummy")
			if n == 0 {
				return nil, false
			}
			out := make([]string, rows)
			out[0] = fmt.Sprintf("bumped %d", n)
			return out, true
		},
		status: func(m Model) (string, string) {
			if ext[int](m, "dummy") > 1 {
				return "dummy heading", ""
			}
			return "", ""
		},
	})
}

func TestDummyFeatureNeedsNoSharedFile(t *testing.T) {
	addDummyFeature(t)
	m, _, _ := newTest(t, "one two three")
	before := m

	if strings.Contains(m.Render(), "bumped") {
		t.Fatal("dummy draws before it is used")
	}
	m, _ = typeKeys(t, m, "x")
	if got := strings.Split(m.Render(), "\n")[0]; got != "bumped 1" {
		t.Errorf("first row after one x = %q, want %q", got, "bumped 1")
	}
	m, _ = typeKeys(t, m, "x")
	if r := m.Render(); !strings.Contains(r, "bumped 2") || !strings.Contains(r, "dummy heading") {
		t.Errorf("after two x the screen is\n%s", r)
	}
	if ext[int](before, "dummy") != 0 {
		t.Error("an earlier copy of the model saw the dummy's state change")
	}
	if m.engine.Pos() != 0 {
		t.Errorf("the dummy key moved the reader to %d", m.engine.Pos())
	}
}
