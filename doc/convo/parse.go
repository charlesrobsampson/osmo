package convo

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/charlesrobsampson/osmo/doc"
)

// MaxInput is the most bytes Parse reads, the same limit as the file reader.
const MaxInput = 64 << 20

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

// Turn is one speaker's contribution. Heading is its heading's index in Result.Doc and
// Words is its span of Result.Doc's words.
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
	doc      *doc.Document
	turns    []Turn
	problems []Problem
	skipped  int
	adapter  string
}

// Doc is the whole conversation as one document.
func (r *Result) Doc() *doc.Document { return r.doc }

// Turns is a copy of the turns, in order.
func (r *Result) Turns() []Turn { return slices.Clone(r.turns) }

// TurnCount is the number of turns.
func (r *Result) TurnCount() int { return len(r.turns) }

// Problems is a copy of the lines that could not be used, in order.
func (r *Result) Problems() []Problem { return slices.Clone(r.problems) }

// Skipped is how many records an adapter left out because their kind is not one it
// reads. Lines that were not usable are in Problems instead.
func (r *Result) Skipped() int { return r.skipped }

// Adapter is the name of the adapter that read the input, or "" when it was read as
// conversation JSON lines or plain text.
func (r *Result) Adapter() string { return r.adapter }

type rawTurn struct {
	role, id      string
	needsDecision bool
	declined      bool
	guess         bool
	text          string
	parts         []Part // set by an adapter; text is then the text parts joined
	line          int    // index of the marker line, or of the first line for text before any marker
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

	a := newAssembly()
	a.problems = problems
	for _, t := range turns {
		if err := a.addTurn(t); err != nil {
			return nil, err
		}
	}
	return a.result(), nil
}

// assembly is a conversation being put together, turn by turn.
type assembly struct {
	show     Show
	b        *doc.Builder
	turns    []Turn
	problems []Problem
}

func newAssembly() *assembly { return &assembly{b: &doc.Builder{}} }

// addTurn parses one turn's text and appends it as the next section. It is the
// one place a turn becomes words and a heading, shared by Parse and Follower.
func (a *assembly) addTurn(t rawTurn) error {
	if t.parts != nil {
		return a.addAdapted(t)
	}
	body, err := doc.ParseMarkdown(strings.NewReader(t.text))
	if err != nil {
		return fmt.Errorf("parse turn %d: %w", len(a.turns)+1, err)
	}
	heading, words := a.b.Section(t.role, body)
	a.turns = append(a.turns, Turn{
		Role: t.role, ID: t.id, NeedsDecision: t.needsDecision, Declined: t.declined, Guess: t.guess,
		Heading: heading,
		Words:   words,
	})
	return nil
}

// result ends the assembly: the builder is spent.
func (a *assembly) result() *Result {
	return &Result{doc: a.b.Build(), turns: a.turns, problems: a.problems}
}
