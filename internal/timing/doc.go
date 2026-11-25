// Package timing is the clock: pacing, speed changes and the estimated time remaining.
//
// An Engine walks a doc.Document one word at a time. Next waits for the current
// word's delay and moves on; the delay is a minute divided by the words per minute,
// stretched for a comma, the end of a sentence or paragraph, and long words (see
// Config for the exact rules and defaults). The speed can change while a word is
// being waited for: the part of the delay not yet spent is carried over at the new
// speed. Remaining says how many words, blocks and how much time are left from a
// position; each block is given a fixed estimate (10 s by default) because the
// reader does not time them.
//
// The engine takes a Clock, so tests use FakeClock (advanced by hand) or an auto
// clock (every wait ends at once) and never sleep.
package timing
