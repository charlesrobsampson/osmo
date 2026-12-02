// Command conversation is a small program that embeds an osmo conversation: a
// list of items on the left, and a conversation about the chosen one in a pane
// on the right. The agent is an echo made in the example, so it runs offline;
// a real host passes conversation.Agent with its own Start instead.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
)

func main() {
	items := os.Args[1:]
	if len(items) == 0 {
		items = []string{"Review the cache plan", "Rename the config keys", "Write the release notes"}
	}
	if _, err := tea.NewProgram(newHost(items)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "conversation:", err)
		os.Exit(1)
	}
}
