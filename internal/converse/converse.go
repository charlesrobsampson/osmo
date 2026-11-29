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

// Tracker follows one reply at a time through the roles of the conversation's
// turns. The reply is the first turn after the send whose role is not the role
// of the turn that was replied to, so a turn the other side writes before the
// reply reaches the conversation is not taken for it; the answer is the first
// turn after the reply by a role other than its own. A reply to one's own last
// turn cannot be told from the turns that follow it and stays pending.
type Tracker struct {
	// Queued, when set, says how many replies the adapter holds back until the
	// other side is free. A reply that is held is pending, and is no
	// interruption of the one being answered.
	Queued func() int

	mu          sync.Mutex
	sentAt      int    // turns there were when the reply went out
	repliedTo   string // role of the last of them
	replyAt     int    // index of the reply turn, or -1 while it is not in the conversation
	inFlight    bool
	interrupted bool
}

// Sent records that a reply went out to a conversation with these turns, given
// as their roles.
func (t *Tracker) Sent(roles []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Queued != nil && t.Queued() > 0 {
		return
	}
	if t.stateLocked(roles, false) != Idle {
		// The answer is still awaited, now to both replies: it is the first turn
		// by the other side after the first one.
		t.interrupted = true
		return
	}
	t.sentAt, t.replyAt, t.inFlight, t.interrupted, t.repliedTo = len(roles), -1, true, false, ""
	if len(roles) > 0 {
		t.repliedTo = roles[len(roles)-1]
	}
}

// State is where the reply stands in a conversation with these turns; ended
// says the conversation will not grow any more.
func (t *Tracker) State(roles []string, ended bool) State {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.inFlight && t.Queued != nil && t.Queued() > 0 {
		return Pending
	}
	return t.stateLocked(roles, ended)
}

func (t *Tracker) stateLocked(roles []string, ended bool) State {
	if !t.inFlight {
		return Idle
	}
	if len(roles) < t.sentAt { // the conversation started over
		t.inFlight, t.interrupted = false, false
		return Idle
	}
	if t.replyAt < 0 {
		for i := t.sentAt; i < len(roles); i++ {
			if roles[i] != t.repliedTo {
				t.replyAt = i
				break
			}
		}
	}
	answered := false
	if t.replyAt >= 0 {
		for _, r := range roles[t.replyAt+1:] {
			answered = answered || r != roles[t.replyAt]
		}
	}
	switch {
	case answered:
		t.inFlight, t.interrupted = false, false
		return Idle
	case t.interrupted || ended:
		return Interrupted
	case t.replyAt >= 0:
		return Answering
	}
	return Pending
}
