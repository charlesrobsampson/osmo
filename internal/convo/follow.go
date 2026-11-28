package convo

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/doc"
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
	format   Format
	patterns []*regexp.Regexp

	size    int
	err     error
	closed  bool
	pending string // the unfinished last line, and a "\r" that may belong to a "\r\n"

	decided   bool
	json      bool
	confirmed bool // Auto only: a line has been a JSON turn, so it is not plain text
	tail      []string
	base      int // lines before tail[0]

	done         *Result
	open         []rawTurn
	openProblems []Problem
	snap         *Result
}

// NewFollower follows input read as f. A finished turn whose role is not user,
// that no explicit mark speaks for, and whose text matches one of patterns, is
// marked Guess.
func NewFollower(f Format, patterns []*regexp.Regexp) *Follower {
	fl := &Follower{format: f, patterns: patterns}
	fl.Reset()
	return fl
}

// Reset forgets everything written, for a file that was cut short or replaced.
func (f *Follower) Reset() {
	*f = Follower{format: f.format, patterns: f.patterns, done: &Result{Doc: &doc.Document{}}}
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
	res := &Result{
		Doc: &doc.Document{
			Words:      slices.Clone(f.done.Doc.Words),
			Sentences:  slices.Clone(f.done.Doc.Sentences),
			Paragraphs: slices.Clone(f.done.Doc.Paragraphs),
			Headings:   slices.Clone(f.done.Doc.Headings),
			Blocks:     slices.Clone(f.done.Doc.Blocks),
		},
		Turns:    slices.Clone(f.done.Turns),
		Problems: slices.Concat(f.done.Problems, f.openProblems),
	}
	for _, t := range f.open {
		// ParseMarkdown reads a string and cannot fail.
		_ = f.add(res, t)
	}
	f.snap = res
	return res
}

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func (f *Follower) add(res *Result, t rawTurn) error {
	t.guess = !t.needsDecision && !t.declined && t.role != "user" &&
		slices.ContainsFunc(f.patterns, func(p *regexp.Regexp) bool { return p.MatchString(t.text) })
	return res.addTurn(t)
}

// push takes complete lines, finishes the turns that can no longer change and
// leaves the open one in f.open.
func (f *Follower) push(lines []string) error {
	for _, l := range lines {
		f.tail = append(f.tail, strings.ToValidUTF8(l, "�"))
	}
	f.snap = nil
	if !f.decided {
		f.decided, f.json = f.format != Auto, f.format == JSONL
		for _, l := range f.tail {
			if trimmed := strings.TrimSpace(l); f.format == Auto && trimmed != "" {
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
		if len(turns) == 0 && f.format == Auto && !f.confirmed {
			// Nothing is JSON yet, and Parse would read the input as text.
			f.open, f.openProblems = readMarkedText(f.tail)
			f.openProblems = at(f.openProblems)
			return nil
		}
		f.confirmed = true
		for _, t := range turns {
			if err := f.add(f.done, t); err != nil {
				return err
			}
		}
		f.done.Problems = append(f.done.Problems, at(problems)...)
		f.base += len(f.tail)
		f.tail, f.open, f.openProblems = nil, nil, nil
		return nil
	}
	turns, problems := readMarkedText(f.tail)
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
			f.done.Problems = append(f.done.Problems, p)
		} else {
			f.openProblems = append(f.openProblems, p)
		}
	}
	f.open = []rawTurn{last}
	f.tail = slices.Clone(f.tail[last.line:])
	f.base += last.line
	return nil
}
