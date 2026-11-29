// Package converse connects the reader to the other side of a conversation: it
// says where the conversation is read from, how a reply is sent, and where a
// reply stands until the other side has answered. It knows nothing about the
// screen, and it starts no process itself: the host passes in what runs them.
package converse

import (
	"errors"
	"io"
	"sync"
)

// ErrNoSend is the reason a conversation cannot be replied to when no command
// was given to send replies with.
var ErrNoSend = errors.New("no --send command to send replies with")

// Input is where the conversation is read from: a file that grows, or a stream
// of conversation text in the plain text form. Exactly one is set.
type Input struct {
	Path   string
	Reader io.Reader
}

// Adapter is one way of talking with the other side. T97 adds a second kind of
// agent on this interface.
type Adapter interface {
	// Input says what to read the conversation from.
	Input() Input
	// Check says before the person writes whether Send can work.
	Check() error
	// Send hands a reply to the other side. It returns when the reply has been
	// delivered, not when it has been answered.
	Send(text string) error
	// Close stops everything the adapter started.
	Close() error
}

// State is where the last reply stands.
type State string

const (
	// Idle: nothing was sent, or the other side has answered.
	Idle State = ""
	// Pending: sent, and not in the conversation yet.
	Pending State = "pending"
	// Answering: the reply is in the conversation and the answer is not.
	Answering State = "answering"
	// Interrupted: another reply went out before the answer came, or the
	// conversation ended while one was awaited.
	Interrupted State = "interrupted"
)

// Tracker follows one reply at a time by counting turns, so it needs no
// knowledge of who spoke a turn: the reply is the first turn after the count at
// the time of sending and the answer is the second.
type Tracker struct {
	mu          sync.Mutex
	sentAt      int
	inFlight    bool
	interrupted bool
}

// Sent records that a reply went out when the conversation had turns turns.
func (t *Tracker) Sent(turns int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.interrupted = t.stateLocked(turns, false) != Idle
	t.sentAt, t.inFlight = turns, true
}

// State is where the reply stands in a conversation of turns turns; ended says
// the conversation will not grow any more.
func (t *Tracker) State(turns int, ended bool) State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stateLocked(turns, ended)
}

func (t *Tracker) stateLocked(turns int, ended bool) State {
	if !t.inFlight {
		return Idle
	}
	switch n := turns - t.sentAt; {
	case n >= 2:
		t.inFlight, t.interrupted = false, false
		return Idle
	case t.interrupted || ended:
		return Interrupted
	case n >= 1:
		return Answering
	}
	return Pending
}
