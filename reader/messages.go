package reader

// Reason says which quit action ended the reading.
type Reason int

const (
	// Quit is q, :q or :x: the place was saved.
	Quit Reason = iota
	// QuitWithoutSaving is :q!: the place was left as it was.
	QuitWithoutSaving
)

// DoneMsg is what a quit action sends the host in place of tea.Quit. The host
// decides what it means: close the pane, go back to a list, end the program.
type DoneMsg struct {
	ID     string // Options.ID of the reader
	Reason Reason
	Pos    int
}

// PositionMsg says where the reader is, after it paused, lost focus, saved on
// its timer or was done. It is not sent for every word: Pos reads the position
// at any time.
type PositionMsg struct {
	ID  string
	Pos int
	WPM int
}

// HeadingMsg says the reader moved into another section, which may be before
// the first heading (Index -1, no title).
type HeadingMsg struct {
	ID      string
	Heading Heading
}

// Heading is a section of the document, for a breadcrumb. Index and Parent are
// indexes of the document's headings; Parent is -1 for a top-level heading.
type Heading struct {
	Index  int
	Level  int
	Title  string
	Parent int
}

// Needs is what the host's own View must ask the terminal for, for the reader
// to work as set up. View returns the same in the tea.View it makes.
type Needs struct {
	Mouse      bool // clicks and the wheel, with positions relative to the pane
	KeyRelease bool // key release events, which the hold keys use
}
