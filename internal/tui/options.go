package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/edit"
	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/block/caps"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// Options says how the model draws itself.
type Options struct {
	// Color turns on colors and the faint status line. Off, the screen is plain
	// text with the same layout, for terminals without color.
	Color bool

	// Theme is the colors drawn when Color is on. The zero Theme, which would
	// be every role black, is taken to mean DefaultTheme.
	Theme Theme

	// AltScreen draws on the alternate screen, so the reader leaves the
	// scrollback as it found it. Off for terminals that do not have one.
	AltScreen bool

	// Title is what is being read: a file name, or stdin for piped text. It is
	// shown on the first row unless TitleMode or the preset hides it.
	Title     string
	TitleMode TitleMode

	// TreeNumbers shows in the tree how many entries each is from the
	// selected one.
	TreeNumbers bool

	// Clock times the hold keys; nil is the real clock.
	Clock timing.Clock

	// Save is told the position and speed when they changed, every SaveEvery
	// and on quit. nil turns saving off. A save that returns an error is tried
	// again at the next tick and on quit, even if nothing moved.
	Save func(pos, wpm int) error

	// Jump is told where the reader was and where it went after a large jump:
	// a section, a percent, the top or the bottom. nil ignores them.
	Jump func(from, to int)

	// Path is the absolute path of the document, to tell a capital mark in this
	// document from one in another. Empty when the document has no file.
	Path string

	// Marks are the document's saved marks and jump trail, and SaveMarks stores
	// them when they changed (with Save's retry rule). nil keeps none.
	Marks     state.Marks
	SaveMarks func(state.Marks) error

	// Globals lists the capital marks and SetGlobal sets one at a position of
	// this document. nil turns capital marks off.
	Globals   func() map[rune]state.Global
	SetGlobal func(r rune, pos int) error

	// OpenDoc is asked to continue reading the document at path from pos, for
	// a capital mark in another document. The model has already saved its own
	// state. An error, such as a document that is gone, leaves the reader where
	// it is and is shown as a message. nil means the host cannot open anything.
	OpenDoc func(path string, pos int) (tea.Cmd, error)

	// Explore is asked to leave the reader for the file explorer on the
	// document's folder. The model has already saved its place. An error, such
	// as a document with no folder, leaves the reader where it is and is shown
	// as a message. nil means the host has no explorer.
	Explore func(Return) (tea.Cmd, error)

	// Copy puts text on the clipboard. nil turns copying off, unless Clipboard
	// is set.
	Copy func(text string) error

	// Clipboard is Copy for a host that lets the program do the writing: it
	// returns the command that puts text on the clipboard. It wins over Copy.
	Clipboard func(text string) tea.Cmd

	// Long is how a long token is shown (ticker by default), and LongLen the
	// width in cells over which a token is long; zero is DefaultLongLen.
	Long    Long
	LongLen int

	// ImageDir is what an image's relative path is read from, normally the
	// document's directory; empty for a document with no file.
	ImageDir string

	// ImageResolver finds the file of an image whose source is epub:, a picture
	// inside a book, and may extract it first. nil shows such an image as its
	// alt text.
	ImageResolver func(src string) (path string, err error)

	// Caps says whether the terminal draws images, and ImageOpener opens a file
	// in the system viewer when it does not (nil when there is none). With
	// neither, an image shows as its alt text and path.
	Caps        caps.Caps
	ImageOpener block.Opener

	// Conversation is the conversation being followed, which is Doc's source,
	// and Feed brings its changes. Conversation nil turns follow mode off. A nil
	// Feed follows nothing more: the turns are marked and can be jumped to.
	Conversation *convo.Result
	Feed         Feed

	// Reply adds a reply turn to the conversation's file; nil when there is none
	// to add to, and ReplyWhy then says why in the status row. Edit opens the
	// editor on a request; nil runs the person's own editor.
	Reply    Replier
	ReplyWhy string
	// Agent is the agent on the other side of the conversation, when it can be
	// steered; nil for files, pipes and agents that cannot. Files lists the
	// files that complete an @ path in the inline reply; nil offers none.
	Agent converse.Agent
	Files func(prefix string) []string
	Edit  func(edit.Request) tea.Cmd

	// Labeler keeps the labels the person gives to a turn marked ?: nil turns
	// the label keys off. AssumeRightAfter, when positive, records a marked turn
	// as right, as an assumed label for review, once the reader has been in it
	// that long without one; zero records nothing without a key press.
	Labeler          Labeler
	AssumeRightAfter time.Duration

	// SpeakerLabel shows who spoke the turn the reader is in, above the word, in
	// a conversation whose turns do not say it in their words.
	SpeakerLabel bool

	// Timestamps shows when each turn was said, in the tree and, with
	// SpeakerLabel, beside the speaker. The reader can flip it with a key.
	Timestamps bool

	// Location is the zone times are shown in; nil is the zone of the clock.
	Location *time.Location

	// Seed is sent to the agent as a reply when the model starts, so a
	// conversation opens with the item it is about. It needs Reply.
	Seed string

	// EndKey, when set, is a key that ends the reading like q does, except
	// while the person is typing a reply, a command or a search.
	EndKey string

	// Quit is what the quit actions end with, after the place is saved (not
	// for :q!). nil ends the program with tea.Quit; a host that owns the
	// program returns a command with its own message instead.
	Quit func(Done) tea.Cmd

	// Mouse asks the terminal to report clicks and the wheel. A terminal that
	// reports them selects text with Shift held.
	Mouse bool

	// ClickPlay lets a click on the reader play and pause. Clicks on the tree
	// and the wheel work whenever Mouse is on.
	ClickPlay bool

	// SaveEvery is the time between saves; zero is 30 seconds.
	SaveEvery time.Duration

	// Mode and Preset name the read mode and the layout to start in; empty
	// is pivot and quiet. They only set the start: the keys change them from
	// there. A name that is not one of them is the default.
	Mode   string
	Preset string

	// Arrangement is how the panes were left when saved; nil is the preset as
	// it is. Choosing another preset forgets it.
	Arrangement *layout.Arrangement

	// Layout is the name a saved layout was chosen by, and Panes the panes it
	// shows: nil is the preset's own, empty is none. Layout is how :w knows the
	// screen is still the one that name stands for.
	Layout string
	Panes  []string

	// Blocks is what the reader does at each kind of block; a kind left out
	// pauses.
	Blocks BlockSettings

	// Keymap is the keys the model starts with, which :e! returns to; nil is
	// the home preset. Session, when set, is applied after it.
	Keymap  keys.Keymap
	Session *Session

	// Settings backs the :set command. nil answers that settings are not
	// available here, which is how a host without a config leaves them off.
	Settings Settings
}

// DefaultSaveEvery is the time between saves when Options.SaveEvery is zero.
const DefaultSaveEvery = 30 * time.Second
