package tea_test

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
)

// reply is a Bubble Tea model that opens the editor and keeps the result.
type reply struct{ text string }

func (m reply) Init() tea.Cmd {
	return edittea.Cmd(edit.Request{Text: "Hi,\n", Context: "Reply to: can you review this?"})
}

func (m reply) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case edittea.SavedMsg:
		// The editor is still open in its tmux split; the draft so far is in msg.Result.
	case edittea.DoneMsg:
		if msg.Err == nil && !msg.Result.Cancelled {
			m.text = msg.Result.Text
		}
	}
	return m, nil
}

func (m reply) View() tea.View { return tea.NewView(m.text) }

func ExampleCmd() {
	var m tea.Model = reply{}
	fmt.Println(m.Init() != nil)
	// Output: true
}
