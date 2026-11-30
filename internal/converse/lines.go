package converse

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

// SendTimeout is how long a reply may wait for the agent to read it before
// Send gives up.
const SendTimeout = 30 * time.Second

// Process is a running agent: what it writes, and where replies to it go.
type Process interface {
	Stdout() io.Reader
	Stdin() io.Writer
	Close() error
}

// Start runs a command as a Process.
type Start func(command string) (Process, error)

type lines struct {
	proc  Process
	out   *io.PipeWriter
	in    *io.PipeReader
	clock timing.Clock
	done  chan struct{}
	close sync.Once

	endedWith atomic.Value // string: how the program ended, for the host to report after the screen is gone

	raw bool // what the program writes is already the conversation

	mu        sync.Mutex // orders what the agent says with the replies
	agentOpen bool       // the last turn written is the agent's
}

// NewLines talks to a program line by line: every line it writes is part of its
// answer, and a reply is one line on its standard input. The conversation the
// reader shows is made here in the plain text form, with turns of the roles
// user and agent. The goroutine that reads the program ends when it closes its
// output or when Close stops it. A reply the program does not read is given up
// after SendTimeout on the clock; the write is left to end when Close closes
// the program's input.
func NewLines(command string, start Start, clock timing.Clock) (Adapter, error) {
	return newLines(command, start, clock, false)
}

// NewPiped is NewLines for a command that already writes the conversation in
// the plain text form, such as an agent piped through a converter: what it
// writes is shown as it is, and a reply is still one line on its input.
func NewPiped(command string, start Start, clock timing.Clock) (Adapter, error) {
	return newLines(command, start, clock, true)
}

func newLines(command string, start Start, clock timing.Clock, raw bool) (Adapter, error) {
	proc, err := start(command)
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", firstWord(command), err)
	}
	in, out := io.Pipe()
	l := &lines{proc: proc, out: out, in: in, clock: clock, raw: raw, done: make(chan struct{})}
	go l.read()
	return l, nil
}

func (l *lines) read() {
	sc := bufio.NewScanner(l.proc.Stdout())
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		l.mu.Lock()
		var err error
		switch {
		case l.raw:
			_, err = io.WriteString(l.out, sc.Text()+"\n")
		default:
			if !l.agentOpen {
				_, err = io.WriteString(l.out, "\n=== agent ===\n")
				l.agentOpen = true
			}
			if err == nil {
				_, err = io.WriteString(l.out, textLine(sc.Text())+"\n")
			}
		}
		l.mu.Unlock()
		if err != nil {
			return
		}
	}
	if p, ok := l.proc.(interface{ Exit() string }); ok {
		l.endedWith.Store(p.Exit())
	}
	l.out.CloseWithError(sc.Err()) // a nil error is a plain end
}

// Ended says how the program ended once it has, "" for a clean end or while it
// runs.
func (l *lines) Ended() string {
	r, _ := l.endedWith.Load().(string)
	return r
}

func (l *lines) Input() Input { return Input{Reader: l.in} }

func (l *lines) Check() error { return nil }

func (l *lines) Send(text string) (err error) {
	line := strings.Join(strings.Fields(text), " ")
	// A converter's answer may be shown before the write of the reply returns,
	// so in the piped form the reply is shown first, and a reply the agent did
	// not get is followed by a note that says so.
	if l.raw {
		if err := l.showReply(line); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				l.mu.Lock()
				io.WriteString(l.out, "\n=== note ===\nThe agent did not get that reply.\n")
				l.mu.Unlock()
			}
		}()
	}
	// The lock is not held here: an agent that does not read must not stop what
	// it says from being shown.
	wrote := make(chan error, 1)
	go func() {
		_, err := io.WriteString(l.proc.Stdin(), line+"\n")
		wrote <- err
	}()
	timer := l.clock.NewTimer(SendTimeout)
	defer timer.Stop()
	select {
	case err := <-wrote:
		if err != nil {
			return fmt.Errorf("send reply: %w", err)
		}
	case <-timer.C():
		return errors.New("send reply: the agent is not reading its input")
	case <-l.done:
		return errors.New("send reply: the conversation is closed")
	}
	if l.raw {
		return nil
	}
	return l.showReply(line)
}

func (l *lines) showReply(line string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.agentOpen = false
	_, err := io.WriteString(l.out, "\n=== user ===\n"+textLine(line)+"\n")
	return err
}

func (l *lines) Close() error {
	l.close.Do(func() { close(l.done) })
	l.in.Close()
	return l.proc.Close()
}

// textLine keeps a line of speech that looks like a turn marker from being one.
func textLine(s string) string {
	if strings.HasPrefix(s, "=== ") && strings.HasSuffix(s, " ===") {
		return " " + s
	}
	return s
}

func firstWord(command string) string {
	f := strings.Fields(command)
	if len(f) == 0 {
		return "command"
	}
	return f[0]
}
