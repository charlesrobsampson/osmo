package convo

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var errClosed = errors.New("follow conversation: stream already closed")

// Follower reads a conversation that is still being written. Bytes go in with
// Write in any pieces; Result is the conversation so far, the same as Parse of
// everything written when the stream ends. It starts no goroutines and is not
// safe for concurrent use.
//
// Only complete lines count: an unfinished last line is held back until its
// newline or Close, so a word is never shown half written. Turns that are
// finished are parsed once; only the open last turn is parsed again, so words
// already read never change position.
type Follower struct {
	opts    Options
	forced  *Adapter // named by Options.Adapter
	adapter *Adapter // reads this stream, once known

	size    int
	err     error
	closed  bool
	pending string // the unfinished last line, and a "\r" that may belong to a "\r\n"

	decided   bool
	json      bool
	confirmed bool // Auto only: a line has been a JSON turn, so it is not plain text
	tail      []string
	base      int // lines before tail[0]

	cur     *rawTurn  // adapter only: the turn more records may still join
	turns   []rawTurn // adapter only: finished turns as read, so Show can change
	skipped int

	now    func() time.Time  // set by Receive: the time of a turn that does not say
	stamps map[int]time.Time // text only: the time given to the turn whose marker is at this line, which is read again until it closes

	done         *assembly
	open         []rawTurn
	openProblems []Problem
	snap         *Result
}

// NewFollower follows input read as f. A finished turn whose role is not user,
// that no explicit mark speaks for, and whose text matches one of patterns, is
// marked Guess.
func NewFollower(f Format, patterns []*regexp.Regexp) *Follower {
	fl, _ := NewFollowerWith(Options{Format: f, Patterns: patterns}) // only a named adapter can fail
	return fl
}

// NewFollowerWith follows input read as o says. It fails only when o.Adapter names
// an adapter that o.Adapters does not hold.
func NewFollowerWith(o Options) (*Follower, error) {
	fl := &Follower{opts: o}
	if o.Adapter != "" {
		i := slices.IndexFunc(o.Adapters, func(a Adapter) bool { return a.Name == o.Adapter })
		if i < 0 {
			return nil, fmt.Errorf("follow conversation: %w %q", ErrUnknownAdapter, o.Adapter)
		}
		fl.forced = &o.Adapters[i]
	}
	fl.Reset()
	return fl, nil
}

// Reset forgets everything written, for a file that was cut short or replaced.
func (f *Follower) Reset() {
	*f = Follower{opts: f.opts, forced: f.forced, adapter: f.forced, done: newAssembly(f.opts)}
}

// Receive makes the turns that arrive from now on, and that carry no time of
// their own, take now() as the time they were received. Turns already read stay
// as they were, so a file loaded at the start gets no invented times. Reset
// forgets it.
func (f *Follower) Receive(now func() time.Time) {
	f.now = now
	f.stamps = map[int]time.Time{}
	if f.adapter == nil && !f.json && len(f.open) > 0 {
		f.stamps[f.base] = time.Time{}
	}
}

// stampText gives the turns of the text tail their received time, once each.
func (f *Follower) stampText(turns []rawTurn) {
	if f.now == nil {
		return
	}
	for i := range turns {
		if !turns[i].time.IsZero() {
			continue
		}
		at := f.base + turns[i].line
		if _, seen := f.stamps[at]; !seen {
			f.stamps[at] = f.now()
		}
		turns[i].time = f.stamps[at]
	}
}

// Write adds bytes to the stream. It returns ErrTooLarge once more than
// MaxInput bytes were written since the last Reset, and keeps returning it.
func (f *Follower) Write(p []byte) error {
	switch {
	case f.err != nil:
		return f.err
	case f.closed:
		return errClosed
	}
	f.size += len(p)
	if f.size > MaxInput {
		f.err = fmt.Errorf("follow conversation: %w (limit %d bytes)", ErrTooLarge, MaxInput)
		return f.err
	}
	s := f.pending + string(p)
	held := ""
	if strings.HasSuffix(s, "\r") {
		held, s = "\r", s[:len(s)-1] // the \n of a \r\n may be in the next write
	}
	s = normalizeNewlines(s)
	i := strings.LastIndexByte(s, '\n')
	if i < 0 {
		f.pending = s + held
		return nil
	}
	f.pending = s[i+1:] + held
	return f.push(strings.Split(s[:i], "\n"))
}

// Close ends the stream: the held-back last line counts.
func (f *Follower) Close() error {
	if f.err != nil || f.closed {
		return f.err
	}
	f.closed = true
	last := normalizeNewlines(f.pending)
	f.pending = ""
	return f.push(strings.Split(last, "\n"))
}

// Result is the conversation so far. It is a new snapshot after a Write, never
// changed afterwards, so another goroutine may read it while Write goes on.
func (f *Follower) Result() *Result {
	if f.snap != nil {
		return f.snap
	}
	snap := &assembly{b: f.done.b.Clone(), turns: slices.Clone(f.done.turns), show: f.done.show, speaker: f.done.speaker, names: f.done.names}
	for _, t := range f.open {
		// ParseMarkdown reads a string and cannot fail.
		_ = f.add(snap, t)
	}
	snap.problems = slices.Concat(f.done.problems, f.openProblems)
	res := snap.result()
	res.skipped = f.skipped
	if f.adapter != nil {
		res.adapter = f.adapter.Name
	}
	f.snap = res
	return res
}

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func (f *Follower) add(a *assembly, t rawTurn) error {
	if t.parts != nil {
		t.text = textOf(t.parts)
	}
	t.guess = !t.needsDecision && !t.declined && t.role != "user" &&
		slices.ContainsFunc(f.opts.Patterns, func(p *regexp.Regexp) bool { return p.MatchString(t.text) })
	return a.addTurn(t)
}

// push takes complete lines, finishes the turns that can no longer change and
// leaves the open one in f.open.
func (f *Follower) push(lines []string) error {
	if f.adapter == nil && !f.decided && f.opts.Format == Auto {
		f.adapter = f.detect(lines)
		if f.adapter != nil {
			f.decided = true
			f.base += len(f.tail) // blank lines only: nothing was decided before
			f.tail = nil
		}
	}
	if f.adapter != nil {
		return f.pushRecords(lines)
	}
	for _, l := range lines {
		f.tail = append(f.tail, strings.ToValidUTF8(l, "�"))
	}
	f.snap = nil
	if !f.decided {
		f.decided, f.json = f.opts.Format != Auto, f.opts.Format == JSONL
		for _, l := range f.tail {
			if trimmed := strings.TrimSpace(l); f.opts.Format == Auto && trimmed != "" {
				f.decided, f.json = true, trimmed[0] == '{'
				break
			}
		}
	}
	at := func(ps []Problem) []Problem {
		for i := range ps {
			ps[i].Line += f.base
		}
		return ps
	}
	if f.json {
		turns, problems := readJSONLines(f.tail)
		if len(turns) == 0 && f.opts.Format == Auto && !f.confirmed {
			// Nothing is JSON yet, and Parse would read the input as text.
			f.open, f.openProblems = readMarkedText(f.tail)
			f.openProblems = at(f.openProblems)
			return nil
		}
		f.confirmed = true
		for _, t := range turns {
			if t.time.IsZero() && f.now != nil {
				t.time = f.now()
			}
			if err := f.add(f.done, t); err != nil {
				return err
			}
		}
		f.done.problems = append(f.done.problems, at(problems)...)
		f.base += len(f.tail)
		f.tail, f.open, f.openProblems = nil, nil, nil
		return nil
	}
	turns, problems := readMarkedText(f.tail)
	f.stampText(turns)
	problems = at(problems)
	if len(turns) == 0 {
		f.open, f.openProblems = nil, problems
		return nil
	}
	last := turns[len(turns)-1]
	for _, t := range turns[:len(turns)-1] {
		if err := f.add(f.done, t); err != nil {
			return err
		}
	}
	closedUpTo := f.base + last.line // problems up to the open turn's first line are final
	f.openProblems = nil
	for _, p := range problems {
		if p.Line <= closedUpTo {
			f.done.problems = append(f.done.problems, p)
		} else {
			f.openProblems = append(f.openProblems, p)
		}
	}
	f.open = []rawTurn{last}
	f.tail = slices.Clone(f.tail[last.line:])
	f.base += last.line
	return nil
}
