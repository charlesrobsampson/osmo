package tea

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
)

// flatten runs a command the way the Bubble Tea runtime does, following
// batches, and returns the messages it produced in order of arrival when
// each batch runs one command after another.
func flatten(cmd tea.Cmd) []tea.Msg {
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, flatten(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// The tmux path needs a tmux server; this checks the message plumbing alone,
// so it runs everywhere.
func TestListenDeliversEverySaveBeforeDone(t *testing.T) {
	saved := make(chan edit.Result, savedBuffer)
	done := make(chan DoneMsg, 1)
	saved <- edit.Result{Text: "one"}
	saved <- edit.Result{Text: "two"}
	done <- DoneMsg{Result: edit.Result{Text: "final"}}

	got := flatten(listen(saved, done))
	if len(got) != 3 {
		t.Fatalf("messages = %v, want two SavedMsg then a DoneMsg", got)
	}
	for i, want := range []string{"one", "two"} {
		if m, ok := got[i].(SavedMsg); !ok || m.Result.Text != want {
			t.Errorf("message %d = %#v, want SavedMsg %q", i, got[i], want)
		}
	}
	if m, ok := got[2].(DoneMsg); !ok || m.Result.Text != "final" {
		t.Errorf("last message = %#v, want DoneMsg", got[2])
	}
}
