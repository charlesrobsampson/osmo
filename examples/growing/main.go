// Command growing is a host that reads a text which arrives while it is read,
// the way an agent's turn does: a command feeds a few words at a time to
// reader.NewGrowing and closes the turn at the end. Press space to start, G to
// catch up with the words that have arrived, q to quit.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/reader"
)

const turn = "A growing document is read while it is written. The reader shows the words that exist, " +
	"waits with a small marker at the last one, and goes on at the same pace when more arrive. " +
	"It never runs ahead of the writer and never skips a word if the writer is faster than the reader."

type tickMsg struct{}

type host struct {
	r     reader.Model
	words []string
	sent  int
	every time.Duration
}

func newHost(every time.Duration, wpm int) (host, error) {
	r, err := reader.NewGrowing(reader.Options{ID: "turn", Color: true, WPM: wpm})
	if err != nil {
		return host{}, err
	}
	r.Focus()
	return host{r: r, words: strings.Fields(turn), every: every}, nil
}

func (h host) tick() tea.Cmd { return tea.Tick(h.every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (h host) Init() tea.Cmd { return tea.Batch(h.r.Init(), h.tick()) }

func (h host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		h.r.SetSize(msg.Width, msg.Height)
		return h, nil
	case reader.DoneMsg:
		return h, tea.Quit
	case tickMsg:
		// Three words at a time, so the writer is sometimes ahead of the reader.
		end := min(h.sent+3, len(h.words))
		cmds := []tea.Cmd{h.r.Append(strings.Join(h.words[h.sent:end], " ") + " ")}
		h.sent = end
		if h.sent < len(h.words) {
			cmds = append(cmds, h.tick())
		} else {
			cmds = append(cmds, h.r.Close())
		}
		return h, tea.Batch(cmds...)
	}
	r, cmd := h.r.Update(msg)
	h.r = r
	return h, cmd
}

func (h host) View() tea.View {
	v := h.r.View()
	v.AltScreen = true
	return v
}

func main() {
	wpm := flag.Int("wpm", 200, "reading speed; the turn arrives at 300 words a minute, so above that the reader waits for it")
	flag.Parse()
	h, err := newHost(600*time.Millisecond, *wpm)
	if err == nil {
		_, err = tea.NewProgram(h).Run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "growing:", err)
		os.Exit(1)
	}
}
