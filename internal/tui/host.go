package tui

import "slices"

// Pos is the position of the word shown.
func (m Model) Pos() int { return m.engine.Pos() }

// HeadingIndex is the index of the heading the position is in, or -1 before
// the first.
func (m Model) HeadingIndex() int { return m.headingAfter(m.engine.Pos()) - 1 }

// Seek moves to pos, clamped to the document, and brings the tree and the other
// features along.
func (m Model) Seek(pos int) Model {
	m.engine.Seek(pos)
	next, _ := m.Update(nil)
	return next.(Model)
}

// Pause stops playing and any hold.
func (m Model) Pause() Model {
	m.endHold()
	m.stop()
	return m
}

// Flush hands the position and speed to Options.Save if they changed.
func (m Model) Flush() { m.save() }

// WPM is the speed now.
func (m Model) WPM() int { return m.engine.Config().WPM }

// ValidMode says whether name is a read mode; empty is the default.
func ValidMode(name string) bool { return name == "" || slices.Contains(modeNames[:], name) }
