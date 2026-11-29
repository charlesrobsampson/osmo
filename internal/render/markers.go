package render

// The glyphs the read modes draw besides words, in one place so they are easy to change.
const (
	guide     = "|" // above and below the word in pivot and ticker mode
	focusMark = "—" // either side of the focus word in scroll mode
)

// Waiting is drawn under the word while the reader waits at the end of a document
// that is still growing; WaitingPlain is its form without color.
const (
	Waiting      = "…"
	WaitingPlain = "..."
)
