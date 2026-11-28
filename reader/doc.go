// Package reader is the osmo reader as a Bubble Tea v2 component for a host
// program to put in a pane: one word at a time, with the tree, search, blocks,
// read modes and command line.
//
// The component never owns the terminal or the program. It does not quit: the
// quit actions come back as DoneMsg. It does not write: copy comes back as a
// command, and files go through the Store the host gives it. What it asks of
// the terminal (mouse, key release) is in Needs and in the tea.View it returns.
// Two readers in one program share nothing. docs/api.md has the contract.
package reader
