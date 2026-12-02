// Package conversation is a conversation with an agent as a Bubble Tea v2
// component for a host's pane, the way package reader is a document. The host
// owns the program, the terminal and the keys; the component has the pane it
// is given, and the keys only while it is focused.
//
// The component never ends the program: every quit action, and ctrl+d, sends
// DoneMsg for the host to act on. The other side of the conversation, the
// clipboard, the editor for long replies and the clock are all passed in.
//
// A host forwards every message to Update, calls SetSize with the pane's size
// before the first View, and Focus when the pane has the keys. Close stops
// what the component started and must be called when the host drops it.
package conversation
