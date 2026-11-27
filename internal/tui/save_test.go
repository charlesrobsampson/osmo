package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

type saved struct{ pos, wpm int }

func newSaving(t *testing.T) (Model, *timing.Engine, *[]saved) {
	t.Helper()
	return newSavingErr(t, nil)
}

// newSavingErr is newSaving with a Save that fails while *fail is true.
func newSavingErr(t *testing.T, fail *bool) (Model, *timing.Engine, *[]saved) {
	t.Helper()
	m, e, clk := newTest(t, "one two three four five six")
	var got []saved
	m = New(m.doc, e, Options{Clock: clk, Save: func(pos, wpm int) error {
		got = append(got, saved{pos, wpm})
		if fail != nil && *fail {
			return errors.New("disk full")
		}
		return nil
	}})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	return m, e, &got
}

func TestInitStartsSaveTimerOnlyWithSave(t *testing.T) {
	m, _, _ := newSaving(t)
	if m.Init() == nil {
		t.Error("no save timer")
	}
	plain, _, _ := newTest(t, "one two")
	if plain.Init() != nil {
		t.Error("timer without a Save")
	}
}

func TestSaveTickSavesOnlyChanges(t *testing.T) {
	m, e, got := newSaving(t)
	m, cmd := send(t, m, saveTickMsg{})
	if len(*got) != 0 {
		t.Fatalf("saved before any move: %v", *got)
	}
	if cmd == nil {
		t.Fatal("timer not re-armed")
	}
	e.Seek(3)
	m, _ = send(t, m, saveTickMsg{})
	if len(*got) != 1 || (*got)[0].pos != 3 {
		t.Fatalf("got %v", *got)
	}
	m, _ = send(t, m, saveTickMsg{})
	if len(*got) != 1 {
		t.Fatalf("saved again without a change: %v", *got)
	}
	e.SetWPM(400)
	send(t, m, saveTickMsg{})
	if len(*got) != 2 || (*got)[1].wpm != 400 {
		t.Fatalf("got %v", *got)
	}
}

func TestQuitSaves(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: 'c', Mod: tea.ModCtrl}} {
		m, e, got := newSaving(t)
		e.Seek(4)
		_, cmd := send(t, m, k)
		if cmd == nil {
			t.Fatal("no quit command")
		}
		if len(*got) != 1 || (*got)[0].pos != 4 {
			t.Fatalf("%v: got %v", k, *got)
		}
	}
}

func TestQuitWithoutChangeDoesNotSave(t *testing.T) {
	m, _, got := newSaving(t)
	send(t, m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if len(*got) != 0 {
		t.Fatalf("got %v", *got)
	}
}

func TestFailedSaveIsRetriedOnQuit(t *testing.T) {
	fail := true
	m, e, got := newSavingErr(t, &fail)
	e.Seek(3)
	m, _ = send(t, m, saveTickMsg{})
	if len(*got) != 1 {
		t.Fatalf("got %v", *got)
	}
	m, _ = send(t, m, saveTickMsg{}) // still failing: tried again
	if len(*got) != 2 {
		t.Fatalf("not retried: %v", *got)
	}
	fail = false
	send(t, m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if len(*got) != 3 || (*got)[2].pos != 3 {
		t.Fatalf("quit did not retry: %v", *got)
	}
}
