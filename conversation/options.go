package conversation

import (
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/edit"
	"github.com/charlesrobsampson/osmo/reader"
)

// Options sets up one conversation. Adapter is the only required field.
type Options struct {
	// ID is sent in every message, so a host with several conversations can
	// tell them apart.
	ID string

	// Adapter is the other side. The component owns it from New on and closes it
	// in Close.
	Adapter Adapter

	// Seed is sent to the agent as a reply once, when the host runs Init, so the
	// conversation opens with the item it is about. The adapter shows it as the
	// first turn.
	Seed string

	// Read says how the conversation text is read; the zero value detects it.
	Read convo.Options

	// SpeakerLabel shows who spoke above the word, and Timestamps when each
	// turn was said, in Location (nil is the zone of the clock).
	SpeakerLabel bool
	Timestamps   bool
	Location     *time.Location

	// Store keeps the speed and place under Key, and the labels the person
	// gives, in the host's own storage. nil keeps nothing. The place only
	// shows when the conversation is whole at the start; its speed always
	// does. A Store that is also a LabelStore turns the label keys on.
	Store reader.Store
	Key   string

	// AssumeRightAfter, when positive and the Store keeps labels, records a
	// turn marked ? as right, as an assumed label for review, once the reader
	// has been in it that long without one.
	AssumeRightAfter time.Duration

	// Clock times the polling of the conversation and the sending of replies;
	// nil is the real clock. Reader.Clock times the playing, and is separate.
	Clock reader.Clock

	// Clipboard puts text on the clipboard. nil asks the program to, with
	// tea.SetClipboard.
	Clipboard func(text string) error

	// Edit opens the editor for a reply written with a. nil runs the person's
	// own editor through the program.
	Edit func(edit.Request) tea.Cmd

	// Files lists the files that complete an @ path in the reply typed with I;
	// nil offers none.
	Files func(prefix string) []string

	// Log hears about sends and follow changes as sizes, counts and durations,
	// never text. nil is silent.
	Log *slog.Logger

	// Reader is how the pane looks and its keys: colors, theme, key preset,
	// mode, mouse. Its ID, Store, Key and Clipboard are ignored: the fields above stand in. A mode
	// left empty is "page". OsmoProgramTune is the osmo program's own hook and
	// has no compatibility promise.
	Reader reader.Options
}

// Reason says which quit action ended the conversation.
type Reason int

const (
	// Quit is q, :q, :x or ctrl+d.
	Quit Reason = iota
	// QuitWithoutSaving is :q!.
	QuitWithoutSaving
)

// DoneMsg is what a quit action sends the host in place of tea.Quit. The host
// decides what it means: close the pane, go back to the list, end the program.
type DoneMsg struct {
	ID     string // Options.ID
	Reason Reason
	Pos    int
}

// Label is one verdict on one turn the reader guessed needs a decision.
type Label struct {
	Turn    int    // index of the turn in the conversation
	ID      string // the turn's id, if it has one
	Verdict string // "right" or "wrong"
	Source  string // "manual", or "assumed" for a guess nobody objected to
}

// LabelStore is what a Store also implements to keep labels. Record may be
// called from a command, so it must be safe to call while the host runs.
type LabelStore interface {
	Record(Label) error
}
