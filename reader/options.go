package reader

import (
	"log/slog"
	"os/exec"
	"time"

	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// Options sets up one reader. The zero value is a plain reader that keeps
// nothing, copies through the program and shows no images.
type Options struct {
	// ID is sent in every message, so a host with several readers can tell them apart.
	ID string

	// Key is where the position is kept in Store. FromPath uses the absolute
	// path when it is empty; a document that is not a file needs one to be kept.
	Key   string
	Store Store

	// Log hears about a growing document, as sizes and counts only: the words so
	// far, how many the reader has not shown yet, and whether it is open. Never
	// text. nil is silent.
	Log *slog.Logger

	// Clock times playing; nil is the real clock.
	Clock Clock

	// Clipboard puts text on the clipboard. nil asks the program to, with
	// tea.SetClipboard, so the host's output does the writing.
	Clipboard func(text string) error

	// Viewer opens an image the terminal cannot draw. nil shows the alt text.
	Viewer func(path string) *exec.Cmd

	// ImageDir is what an image's relative path is read from; FromPath sets it.
	ImageDir string

	// ImageResolver finds the file of an image inside a book (a source that starts
	// with doc.EPUBImageSource), extracting it first if need be. nil shows such an
	// image as its alt text.
	ImageResolver func(src string) (path string, err error)

	// Color draws with Theme (nil is the default theme). Off is plain text.
	// Plain forces color off, over a Color the user's config or Over brought
	// in: a bool cannot tell "off" from "not set".
	Color bool
	Plain bool
	Theme *Theme

	// Pacing replaces osmo's pauses whole; nil keeps them. The speed is WPM.
	Pacing *Pacing

	// Blocks is what the reader does at each kind of block: "table", "code",
	// "image" or "diagram" to "pause" or "skip". A kind left out pauses.
	Blocks map[string]string

	// Keys replaces the keys of an action, by name, over the KeyPreset (home
	// when empty). An empty list unbinds the action.
	Keys      map[string][]string
	KeyPreset string

	// Mouse and KeyRelease are what the reader will ask for through Needs and
	// View. Mouse messages must come with positions relative to the pane.
	Mouse      bool
	KeyRelease bool

	// Start, when set, is where to begin instead of the saved place: a
	// position, or a heading by title or by index. At most one.
	StartPos     *int
	StartTitle   string
	StartHeading *int

	// WPM is the speed when nothing is saved; zero is 300.
	WPM int

	// Mode and Preset name the read mode and layout to start in.
	Mode   string
	Preset string

	// SaveEvery is the time between position messages and saves; zero is 30 seconds.
	SaveEvery time.Duration

	// Markdown reads FromString text as Markdown (headings, blocks) rather
	// than plain text.
	Markdown bool

	// OsmoProgramTune is for the osmo program, not for hosts: it is not stable
	// and has no compatibility promise. It is given the reader's internal
	// options and timing settings to change before the reader is built, which
	// no code outside this module can do.
	OsmoProgramTune func(*tui.Options, *timing.Config)
}

// Pacing is how long the reader lingers. Multiples below 1 count as 1, and 0
// turns LongWordLen, PartLen and LongSentenceWords off.
type Pacing struct {
	CommaMult, ClauseMult, SentenceMult, ParagraphMult float64
	LongWordLen                                        int
	LongWordMult                                       float64
	PartLen                                            int
	BlockSeconds                                       float64
	LongSentenceWords                                  int
}

// Theme is every color the reader draws, as 256-color numbers; Word may be -1
// for the terminal's own. A Theme with every field zero is the default theme.
type Theme struct {
	Word, Pivot, Guide, Context, Status, Title, Keyword, String, Number, Comment, Frame int
	TreeNumbers, TreeNumberCurrent                                                      int
	Decision, Guess                                                                     int
}

// Clock is the time the reader plays by. A host's tests give a fake one.
type Clock interface {
	Now() time.Time
	NewTimer(d time.Duration) Timer
}

// Timer fires once.
type Timer interface {
	C() <-chan time.Time
	Stop() bool
}
