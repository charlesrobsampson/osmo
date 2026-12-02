package conversation

import (
	"log/slog"

	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/reader"
)

// Adapter is the other side of a conversation: where it is read from, how a
// reply is sent, and how it is stopped. A host can write its own.
type Adapter = converse.Adapter

// Start runs a command as a Process; the host decides how, so a host that
// manages its own children is not given another way.
type Start = converse.Start

// Process is a started command: what it writes, what it is given, and its end.
type Process = converse.Process

// Run runs a command with text on its standard input, to send a reply.
type Run = converse.Run

// Agent talks to an agent program that speaks stream-json on its standard
// input and output, such as claude: command is what Start runs.
func Agent(command string, start Start, clock reader.Clock, log *slog.Logger) (Adapter, error) {
	return converse.NewStreamJSON(command, start, clockOf(clock), converse.StreamOptions{Log: log})
}

// Lines talks to a program that reads a reply per line and writes the
// conversation in the plain text form.
func Lines(command string, start Start, clock reader.Clock) (Adapter, error) {
	return converse.NewLines(command, start, clockOf(clock))
}

// File follows a conversation file that another program writes; a reply is
// given to the send command on its standard input.
func File(path, send string, run Run) Adapter {
	return converse.NewFile(path, send, run)
}
