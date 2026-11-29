// Package convo keeps what a person says about osmo's guesses at a followed
// conversation. It only writes: nothing in osmo reads the labels back.
package convo

import (
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// Verdict is what the person said of a guess.
type Verdict string

const (
	Right Verdict = "right"
	Wrong Verdict = "wrong"
)

// Source says who gave the label. An Assumed label is a guess that nobody
// objected to, so it is only a hint and always needs a person's review.
type Source string

const (
	Manual  Source = "manual"
	Assumed Source = "assumed"
)

const labelsVersion = 1

// Label is one verdict on one turn that a follow pattern guessed needs a decision.
type Label struct {
	Turn    int // index of the turn in the conversation
	ID      string
	Verdict Verdict
	Source  Source
	Text    string // the turn's words; kept only when the recorder keeps text
}

// line is the JSON on disk, one per label.
type line struct {
	V      int    `json:"v"`
	At     string `json:"at"`
	Turn   int    `json:"turn"`
	ID     string `json:"id,omitempty"`
	Guess  string `json:"guess"`
	Label  string `json:"label"`
	Source string `json:"source"`
	Review bool   `json:"review,omitempty"`
	Text   string `json:"text,omitempty"`
}

// Recorder appends labels to a file it opens on the first one, so a person who
// never labels leaves no file behind.
type Recorder struct {
	open     func() (io.WriteCloser, error)
	now      func() time.Time
	keepText bool
	out      io.WriteCloser
}

// NewRecorder writes through open, which is called when the first label comes
// and again after a failure. now stamps each label.
func NewRecorder(open func() (io.WriteCloser, error), now func() time.Time, keepText bool) *Recorder {
	return &Recorder{open: open, now: now, keepText: keepText}
}

// Record appends the label as one line. A failure leaves the file as it was and
// the next Record tries again.
func (r *Recorder) Record(l Label) error {
	rec := line{V: labelsVersion, At: r.now().UTC().Format(time.RFC3339), Turn: l.Turn, ID: l.ID,
		Guess: "decision", Label: string(l.Verdict), Source: string(l.Source), Review: l.Source == Assumed}
	if r.keepText {
		rec.Text = l.Text
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("encode label: %w", err)
	}
	if r.out == nil {
		// Only on success: a failed open may answer a nil *os.File, which is not a nil r.out.
		out, err := r.open()
		if err != nil {
			return fmt.Errorf("open labels: %w", err)
		}
		r.out = out
	}
	if _, err := r.out.Write(append(b, '\n')); err != nil {
		return fmt.Errorf("write label: %w", err)
	}
	return nil
}

// Close closes the file if a label opened it.
func (r *Recorder) Close() error {
	if r.out == nil {
		return nil
	}
	out := r.out
	r.out = nil
	if err := out.Close(); err != nil {
		return fmt.Errorf("close labels: %w", err)
	}
	return nil
}
