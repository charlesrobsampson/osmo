package convo

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/doc"
)

// MaxInput is the most bytes Parse reads, the same limit as the file reader.
const MaxInput = 64 << 20

// maxHeadingLevel is the deepest level of the section tree, Markdown's h6.
const maxHeadingLevel = 6

// ErrTooLarge is returned when the input is longer than MaxInput.
var ErrTooLarge = errors.New("conversation is too large")

// Format says how to read the input.
type Format int

const (
	// Auto tries JSON lines when the first non-blank line starts with "{" and reads plain
	// text when no line is a turn, and for any other input.
	Auto Format = iota
	Text
	JSONL
)

// Turn is one speaker's contribution. Heading indexes Result.Doc.Headings and Words
// is the turn's span of Result.Doc.Words.
type Turn struct {
	Role          string
	ID            string
	NeedsDecision bool
	Declined      bool // the producer said needs_decision is false, so no heuristic may say otherwise
	Guess         bool // a follow pattern matched; never set with NeedsDecision or Declined
	Heading       int
	Words         doc.Span
}

// Problem is a line that could not be used. It never holds the line's text, so it is
// safe to log.
type Problem struct {
	Line   int // 1-based
	Reason string
}

// Result holds every turn as one document, in order, each turn a level-1 heading
// titled with its role and read as Markdown. A heading inside a turn is nested under
// the turn's heading. The role is not a word of the document.
type Result struct {
	Doc      *doc.Document
	Turns    []Turn
	Problems []Problem
}

type rawTurn struct {
	role, id      string
	needsDecision bool
	declined      bool
	guess         bool
	text          string
	line          int // index of the marker line, or of the first line for text before any marker
}

// Parse reads r to the end. A malformed line is reported in Result.Problems and
// reading goes on; the error is only for a failed read or input over MaxInput.
func Parse(r io.Reader, f Format) (*Result, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxInput+1))
	if err != nil {
		return nil, fmt.Errorf("read conversation: %w", err)
	}
	if len(raw) > MaxInput {
		return nil, fmt.Errorf("read conversation: %w (limit %d bytes)", ErrTooLarge, MaxInput)
	}
	s := strings.ToValidUTF8(string(raw), "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")

	auto := f == Auto
	if auto {
		f = Text
		for _, line := range lines {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				if trimmed[0] == '{' {
					f = JSONL
				}
				break
			}
		}
	}

	var turns []rawTurn
	var problems []Problem
	if f == JSONL {
		turns, problems = readJSONLines(lines)
		if auto && len(turns) == 0 {
			turns, problems = readMarkedText(lines)
		}
	} else {
		turns, problems = readMarkedText(lines)
	}

	res := &Result{Doc: &doc.Document{}, Problems: problems}
	for _, t := range turns {
		if err := res.addTurn(t); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// addTurn parses one turn's text and appends it as the next section. It is the
// one place a turn becomes words and a heading, shared by Parse and Follower.
func (r *Result) addTurn(t rawTurn) error {
	d, err := doc.ParseMarkdown(strings.NewReader(t.text))
	if err != nil {
		return fmt.Errorf("parse turn %d: %w", len(r.Turns)+1, err)
	}
	words, sentences, paragraphs := len(r.Doc.Words), len(r.Doc.Sentences), len(r.Doc.Paragraphs)
	for _, w := range d.Words {
		w.Sentence += sentences
		w.Paragraph += paragraphs
		r.Doc.Words = append(r.Doc.Words, w)
	}
	for _, sp := range d.Sentences {
		r.Doc.Sentences = append(r.Doc.Sentences, doc.Span{Start: sp.Start + words, End: sp.End + words})
	}
	for _, sp := range d.Paragraphs {
		r.Doc.Paragraphs = append(r.Doc.Paragraphs, doc.Span{Start: sp.Start + words, End: sp.End + words})
	}
	for _, b := range d.Blocks {
		b.Pos += words
		r.Doc.Blocks = append(r.Doc.Blocks, b)
	}

	turnHeading := len(r.Doc.Headings)
	r.Doc.Headings = append(r.Doc.Headings, doc.Heading{Level: 1, Title: t.role, Pos: words, Parent: -1})
	// The cap can make two levels equal, so parents are found again here instead of copied.
	open := []int{turnHeading}
	for _, h := range d.Headings {
		h.Level = min(h.Level+1, maxHeadingLevel)
		h.Pos += words
		for r.Doc.Headings[open[len(open)-1]].Level >= h.Level {
			open = open[:len(open)-1]
		}
		h.Parent = open[len(open)-1]
		open = append(open, len(r.Doc.Headings))
		r.Doc.Headings = append(r.Doc.Headings, h)
	}
	r.Turns = append(r.Turns, Turn{
		Role: t.role, ID: t.id, NeedsDecision: t.needsDecision, Declined: t.declined, Guess: t.guess,
		Heading: turnHeading,
		Words:   doc.Span{Start: words, End: len(r.Doc.Words)},
	})
	return nil
}
