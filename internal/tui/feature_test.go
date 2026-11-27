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
		// Once bumped it takes the speed key before the keymap sees it, and
		// has the keyboard once bumped twice.
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			return m, nil, ext[int](m, "dummy") > 0 && msg.Text == "s"
		},
		modal: func(m Model) bool { return ext[int](m, "dummy") > 1 },
		side: func(m Model, rows int) ([]string, int, bool) {
			if ext[int](m, "dummy") == 0 {
				return nil, 0, false
			}
			lines := make([]string, rows)
			for i := range lines {
				lines[i] = "SIDE      "
			}
			return lines, 10, true
		},
		sync: func(m Model) Model {
			setExt(&m, "dummy-seen", m.engine.Pos())
			return m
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
	if got := strings.Split(m.Render(), "\n")[0]; !strings.HasSuffix(got, "|bumped 1") {
		t.Errorf("first row after one x = %q, want the body \"bumped 1\" beside the side column", got)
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

func TestDummyFeatureHooks(t *testing.T) {
	addDummyFeature(t)
	m, _, _ := newTest(t, "one two three")
	m = resize(t, m, 70, 10)
	wpm := m.engine.Config().WPM

	m, _ = typeKeys(t, m, "s")
	if got := m.engine.Config().WPM; got != wpm-wpmStep {
		t.Fatalf("before the dummy is bumped s gives %d wpm, want %d", got, wpm-wpmStep)
	}
	m, _ = typeKeys(t, m, "x")
	m, _ = typeKeys(t, m, "s")
	if got := m.engine.Config().WPM; got != wpm-wpmStep {
		t.Errorf("the key hook did not take s before the keymap: %d wpm, want %d", got, wpm-wpmStep)
	}
	if first := strings.Split(m.Render(), "\n")[1]; !strings.HasPrefix(first, "SIDE      |") {
		t.Errorf("side column missing beside the reader: %q", first)
	}

	m, _ = typeKeys(t, m, "l")
	if seen := ext[int](m, "dummy-seen"); seen != m.engine.Pos() || seen == 0 {
		t.Errorf("sync saw position %d, the reader is at %d", seen, m.engine.Pos())
	}
}

func TestModalFeatureKeepsHoldAlive(t *testing.T) {
	addDummyFeature(t)
	for _, tc := range []struct {
		name    string
		bumps   string
		reading bool
	}{
		{"not modal: release ends the hold", "x", false},
		{"modal: release is ignored", "xx", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _, _ := newTest(t, "one two three four five")
			m, _ = send(t, m, eventTypes)
			m, _ = typeKeys(t, m, tc.bumps)
			m, _ = send(t, m, press('j'))
			if !m.hold.Reading() {
				t.Fatal("j did not start a hold")
			}
			m, _ = send(t, m, release('j'))
			if got := m.hold.Reading(); got != tc.reading {
				t.Errorf("reading after release = %v, want %v", got, tc.reading)
			}
		})
	}
}
