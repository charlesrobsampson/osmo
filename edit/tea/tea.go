// Package tea runs an edit session from a Bubble Tea program. The program
// sends Cmd and handles SavedMsg and DoneMsg; it never touches the terminal
// handover itself.
package tea

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
)

// DoneMsg arrives once, when the editor has closed.
type DoneMsg struct {
	Result edit.Result
	Err    error
	// Exit is the editor's non-zero exit status, 0 when it ended cleanly; -1
	// when the status is unknown. Result.Cancelled is also true then.
	Exit int
}

// SavedMsg arrives each time the editor saves the draft while it is open.
// It is sent only when the editor opens in a tmux split or window; when the
// editor takes the terminal the program is paused and sees only DoneMsg.
type SavedMsg struct {
	Result edit.Result
}

// savedBuffer is how many saves may wait for the program. Further saves while
// the program is stalled are dropped, and the DoneMsg still has the final text.
const savedBuffer = 16

// Cmd opens the editor for req. The returned command ends when the editor
// closes, which is the only way to stop it; close the editor to stop.
func Cmd(req edit.Request) tea.Cmd {
	return func() tea.Msg {
		saved := make(chan edit.Result, savedBuffer)
		req.OnSave = func(r edit.Result) {
			select {
			case saved <- r:
			default:
			}
		}
		p, err := edit.Prepare(req)
		if err != nil {
			return DoneMsg{Err: err}
		}
		if !p.Split() {
			return tea.ExecProcess(p.Command(), func(runErr error) tea.Msg {
				defer p.Close()
				res, err := p.Finish(runErr)
				return DoneMsg{Result: res, Err: err, Exit: p.ExitCode()}
			})()
		}
		done := make(chan DoneMsg, 1)
		go func() {
			defer p.Close()
			res, err := p.Run(context.Background())
			done <- DoneMsg{Result: res, Err: err, Exit: p.ExitCode()}
		}()
		return listen(saved, done)()
	}
}

// listen waits for the next event. A save is returned together with the
// command that listens again, so the program sees every SavedMsg and then
// DoneMsg without having to chain anything itself.
func listen(saved <-chan edit.Result, done chan DoneMsg) tea.Cmd {
	return func() tea.Msg {
		var r edit.Result
		select {
		case r = <-saved:
		default:
			select {
			case r = <-saved:
			case d := <-done:
				// Saves are queued before the editor reports done; deliver them first.
				select {
				case r = <-saved:
					done <- d
				default:
					return d
				}
			}
		}
		return tea.BatchMsg{func() tea.Msg { return SavedMsg{Result: r} }, listen(saved, done)}
	}
}
