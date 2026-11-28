package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

type hostQuit struct{ pos int }

func TestQuitActionsAskTheHost(t *testing.T) {
	tests := []struct {
		name      string
		keys      string
		wantSaved bool
	}{
		{"q key", "q", true},
		{"colon q", ":q\n", true},
		{"colon x", ":x\n", true},
		{"colon q bang", ":q!\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e, _ := newTest(t, "one two three")
			e.Seek(2)
			var got *Done
			m.opts.Quit = func(d Done) tea.Cmd { got = &d; return func() tea.Msg { return hostQuit{d.Pos} } }
			var cmd tea.Cmd
			for _, r := range tt.keys {
				k := tea.Msg(press(r))
				if r == '\n' {
					k = enter
				}
				m, cmd = send(t, m, k)
			}
			if got == nil {
				t.Fatal("Quit was not asked")
			}
			if got.Pos != 2 || got.Saved != tt.wantSaved {
				t.Errorf("Done = %+v, want pos 2 saved %v", *got, tt.wantSaved)
			}
			if msg := cmd(); msg != (hostQuit{2}) {
				t.Errorf("command gave %v, want the host's message", msg)
			}
		})
	}
}

func TestQuitEndsTheProgramWithoutAHost(t *testing.T) {
	m, _, _ := newTest(t, "one two")
	_, cmd := send(t, m, press('q'))
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q did not give tea.Quit")
	}
}
