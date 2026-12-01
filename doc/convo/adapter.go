package convo

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/charlesrobsampson/osmo/doc"
)

// PartKind says what a Part of a turn is.
type PartKind int

const (
	PartText PartKind = iota
	PartThinking
	PartToolCall
	PartToolResult
)

// Part is a piece of a turn. Text is read as Markdown. A text part is the turn's own
// text; the others become sections nested under the turn, titled "thinking",
// "tool: <Name>" and "result".
type Part struct {
	Kind PartKind
	Name string // the tool, for a PartToolCall
	Text string
}

// Record is what one line of a tool's transcript says.
//
// Role is "user", "agent" or another word. An empty Role continues the turn that is
// open, which is how a tool result joins the call it answers. A record whose Role
// and non-empty ID are those of the open turn joins it too, so a tool that writes
// one line per content block of a message gives one turn. No parts and no
// NeedsDecision means there is nothing to add.
type Record struct {
	Role          string
	ID            string
	Time          time.Time // when the tool says the record was written; zero when it does not say
	Name          string    // what the tool calls the speaker, when it says; the config's names win over it
	Parts         []Part
	NeedsDecision *bool // as in the JSON lines form: what the tool says wins over the guess
}

// Adapter reads one tool's transcript. It is a plain value: osmo keeps no list of
// them, and the caller passes the ones it wants in Options.
type Adapter struct {
	Name string

	// Detect says whether input whose first non-blank line is firstLine is this
	// tool's. It sees one line so that the answer does not depend on how the bytes
	// of a followed file arrive.
	Detect func(firstLine string) bool

	// Record reads one line. It returns ErrSkip for a record of a kind it does not
	// read, and any other error for a line it cannot use. A *RecordError sets the
	// reason shown for that line; other errors get a generic one, because an error
	// from a decoder can quote the line.
	Record func(line []byte) (Record, error)
}

// ErrSkip is returned by Adapter.Record for a record that is valid but of a kind the
// adapter does not read. It is counted in Result.Skipped and is never a problem.
var ErrSkip = errors.New("record kind is not read")

// ErrUnknownAdapter is returned when Options.Adapter is not one of Options.Adapters.
var ErrUnknownAdapter = errors.New("no adapter named")

// RecordError is an unusable line with the reason to show for it. The reason must
// not repeat the line.
type RecordError struct{ Reason string }

func (e *RecordError) Error() string { return e.Reason }

// Show is how much of what the parts hold is read.
type Show int

const (
	ShowText  Show = iota // what was said
	ShowTools             // and the tool calls and results
	ShowAll               // and thinking
)

// Speaker is how the speaker of a turn is told to the reader.
type Speaker int

const (
	SpeakerOff   Speaker = iota // Turn.Speaker is set and nothing is added to the words
	SpeakerWords                // "from: <name>" opens the turn as words, in a paragraph of its own
	SpeakerLabel                // the words are the turn's own; the caller shows Turn.Speaker apart from them
)

// Options is how to read a conversation. The zero value is Auto with no adapters.
type Options struct {
	Format   Format
	Adapters []Adapter         // asked in order by Auto, before JSON lines and plain text
	Adapter  string            // reads everything with the adapter of this name, whatever Format says
	Show     Show              // what of an adapter's parts is read
	Speaker  Speaker           // whether and how the speaker of each turn is said
	Names    map[string]string // display name by role, for turns that carry no name
	Patterns []*regexp.Regexp
}

// ParseWith is Parse with Options. The error is for a failed read, input over
// MaxInput, or an Adapter that is not in Adapters.
func ParseWith(r io.Reader, o Options) (*Result, error) {
	fl, err := NewFollowerWith(o)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, MaxInput+1))
	if err != nil {
		return nil, fmt.Errorf("read conversation: %w", err)
	}
	if err := fl.Write(raw); err != nil {
		return nil, err
	}
	if err := fl.Close(); err != nil {
		return nil, err
	}
	return fl.Result(), nil
}

// SetShow changes what is read from now on and for what was read already: the turns
// of an adapter are put together again, so positions in the document change and the
// caller should keep its place by turn. Input read as text or JSON lines is not
// affected.
func (f *Follower) SetShow(s Show) {
	f.opts.Show = s
	f.snap = nil
	if f.adapter == nil || f.done.show == s {
		return
	}
	a := newAssembly(f.opts)
	a.problems = f.done.problems
	for _, t := range f.turns {
		_ = f.add(a, t) // ParseMarkdown reads a string and cannot fail
	}
	f.done = a
}

// Adapter is the name of the adapter reading the stream, or "" while it is not known
// or when none is.
func (f *Follower) Adapter() string {
	if f.adapter == nil {
		return ""
	}
	return f.adapter.Name
}

func (f *Follower) detect(lines []string) *Adapter {
	i := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) != "" })
	if i < 0 {
		return nil
	}
	for j := range f.opts.Adapters {
		if f.opts.Adapters[j].Detect != nil && f.opts.Adapters[j].Detect(lines[i]) {
			return &f.opts.Adapters[j]
		}
	}
	return nil
}

// pushRecords reads complete lines with the adapter. Every line stands alone, so
// nothing is held back but the turn that later records may still join.
func (f *Follower) pushRecords(lines []string) error {
	f.snap = nil
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		rec, err := f.adapter.Record([]byte(l))
		var bad *RecordError
		switch {
		case errors.Is(err, ErrSkip):
			f.skipped++
			continue
		case errors.As(err, &bad):
			f.done.problems = append(f.done.problems, Problem{Line: f.base + i + 1, Reason: bad.Reason})
			continue
		case err != nil:
			f.done.problems = append(f.done.problems, Problem{Line: f.base + i + 1, Reason: "not a record of this format"})
			continue
		}
		if len(rec.Parts) == 0 && rec.NeedsDecision == nil {
			continue
		}
		if f.cur != nil && (rec.Role == "" || rec.Role == f.cur.role && rec.ID != "" && rec.ID == f.cur.id) {
			f.cur.parts = append(f.cur.parts, rec.Parts...)
			if f.cur.defaultName == "" {
				f.cur.defaultName = rec.Name
			}
			if f.cur.time.IsZero() {
				f.cur.time = rec.Time
			}
			if rec.NeedsDecision != nil {
				f.cur.needsDecision, f.cur.declined = *rec.NeedsDecision, !*rec.NeedsDecision
			}
			continue
		}
		if err := f.finishTurn(); err != nil {
			return err
		}
		role := rec.Role
		if role == "" {
			role = "agent"
		}
		f.cur = &rawTurn{role: role, id: rec.ID, defaultName: rec.Name, parts: slices.Clone(rec.Parts), time: rec.Time}
		if f.cur.time.IsZero() && f.now != nil {
			f.cur.time = f.now()
		}
		if rec.NeedsDecision != nil {
			f.cur.needsDecision, f.cur.declined = *rec.NeedsDecision, !*rec.NeedsDecision
		}
	}
	f.base += len(lines)
	f.open = nil
	if f.cur != nil {
		f.open = []rawTurn{*f.cur}
	}
	return nil
}

func (f *Follower) finishTurn() error {
	if f.cur == nil {
		return nil
	}
	f.turns = append(f.turns, *f.cur)
	err := f.add(f.done, *f.cur)
	f.cur = nil
	return err
}

func textOf(parts []Part) string {
	var texts []string
	for _, p := range parts {
		if p.Kind == PartText {
			texts = append(texts, p.Text)
		}
	}
	return strings.Join(texts, "\n\n")
}

// addAdapted adds a turn with parts: its text first, then each shown part as a
// section nested under it. A turn with nothing to show is left out.
func (a *assembly) addAdapted(t rawTurn) error {
	var nested []Part
	for _, p := range t.parts {
		if p.Kind == PartThinking && a.show == ShowAll || (p.Kind == PartToolCall || p.Kind == PartToolResult) && a.show >= ShowTools {
			nested = append(nested, p)
		}
	}
	if t.text == "" && len(nested) == 0 {
		return nil
	}
	speaker := a.speakerOf(t)
	body, err := doc.ParseMarkdown(strings.NewReader(a.withSpeaker(speaker, t.text)))
	if err != nil {
		return fmt.Errorf("parse turn %d: %w", len(a.turns)+1, err)
	}
	heading, words := a.b.Section(t.role, body)
	for _, p := range nested {
		title := "thinking"
		switch p.Kind {
		case PartToolCall:
			title = "tool: " + p.Name
		case PartToolResult:
			title = "result"
		}
		pb, err := doc.ParseMarkdown(strings.NewReader(p.Text))
		if err != nil {
			return fmt.Errorf("parse turn %d: %w", len(a.turns)+1, err)
		}
		_, w := a.b.Subsection(title, pb)
		words.End = w.End
	}
	a.turns = append(a.turns, Turn{
		Role: t.role, Speaker: speaker, ID: t.id, NeedsDecision: t.needsDecision, Declined: t.declined, Guess: t.guess, Time: t.time,
		Heading: heading,
		Words:   words,
	})
	return nil
}
