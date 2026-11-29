package timing

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/charlesrobsampson/osmo/doc"
)

// ErrAtHead is what Next returns when the last word of an open document has been
// shown for its whole delay and there is no word after it yet. The position stays
// on that word. Call Next again once Grow has brought more words: the next one
// is then reached at once, and shown for its own delay. Once the document is
// closed Next ends the text as usual.
var ErrAtHead = errors.New("no more words yet")

// Left is what remains of a text from some position.
type Left struct {
	Words  int           // words not yet finished, counting the word at the position
	Blocks int           // blocks still ahead
	Time   time.Duration // word delays at the current speed plus Blocks * BlockEstimate
}

// Engine is the reading clock. It holds a position in a document and says when to
// move to the next word. It is safe to call SetWPM, SetConfig, Seek and Remaining
// from one goroutine while another is inside Next; only one Next may run at a time.
//
// Position is a word index from 0 to WordCount. WordCount means the end of the
// text: it is never passed.
type Engine struct {
	doc   *doc.Document
	clock Clock

	mu  sync.Mutex
	cfg Config
	pos int

	// frac is how much of the current word's delay is still to wait, from 0 to 1.
	// Pausing or changing speed keeps it, so a word is not shown twice as long.
	frac float64

	// part is the part of the current word being shown, 0 for a word shown whole.
	part int

	// The wait in progress, if any, so the time already spent can be worked out.
	waiting   bool
	waitStart time.Time
	waitFull  time.Duration

	wake chan struct{} // tells a waiting Next that the position or speed changed

	delays     []time.Duration         // delays[i] is the time word i is shown
	parts      map[int][]time.Duration // the delay of each part of the words shown in parts
	cum        []time.Duration         // cum[i] is the sum of delays[:i], so len(cum) = words+1
	blocksFrom []int                   // blocksFrom[i] is the blocks ahead of position i
}

// New makes an engine at position 0. A nil document is an empty one. The config
// is normalized (see Config).
func New(d *doc.Document, cfg Config, clock Clock) *Engine {
	if d == nil {
		d = &doc.Document{}
	}
	if clock == nil {
		clock = RealClock{}
	}
	e := &Engine{doc: d, clock: clock, frac: 1, wake: make(chan struct{}, 1)}
	e.cfg = cfg.normalize()
	e.build()
	return e
}

// build recomputes the per-word tables for the current config.
func (e *Engine) build() {
	n := e.doc.WordCount()
	e.delays = make([]time.Duration, n)
	e.cum = make([]time.Duration, n+1)
	e.parts = map[int][]time.Duration{}
	pauses := e.cfg.pauses(e.doc)
	for i := 0; i < n; i++ {
		e.delays[i] = e.cfg.delay(e.doc, i, pauses[i])
		if parts := e.cfg.partDelays(e.doc, i, pauses[i]); parts != nil {
			e.parts[i] = parts
			e.delays[i] = 0
			for _, p := range parts {
				e.delays[i] += p
			}
		}
		e.cum[i+1] = e.cum[i] + e.delays[i]
	}
	// A block sits before the word at its Pos; one after the last word has Pos == n
	// and is still ahead from every position before the end. The end of the text
	// counts as done, so nothing is ahead at position n.
	e.blocksFrom = make([]int, n+1)
	for _, b := range e.doc.Blocks() {
		e.blocksFrom[min(max(b.Pos, 0), n)]++
	}
	for i := n - 1; i >= 0; i-- {
		e.blocksFrom[i] += e.blocksFrom[i+1]
	}
	e.blocksFrom[n] = 0
}

// Config returns the config in force, after normalizing.
func (e *Engine) Config() Config {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg
}

// Pos is the current word position.
func (e *Engine) Pos() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pos
}

// Part is the part of the current word being shown: 0 for a word shown whole and
// for the first part of one shown in parts (see Config.PartLen).
func (e *Engine) Part() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.part
}

// Delay is how long the word at pos is shown at the current speed, all its parts
// together; 0 outside the text.
func (e *Engine) Delay(pos int) time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if pos < 0 || pos >= len(e.delays) {
		return 0
	}
	return e.delays[pos]
}

// SetWPM changes the speed. A word being waited for keeps the share of its delay
// not yet spent and finishes it at the new speed.
func (e *Engine) SetWPM(wpm int) {
	e.mu.Lock()
	cfg := e.cfg
	e.mu.Unlock()
	cfg.WPM = wpm
	e.SetConfig(cfg)
}

// SetConfig changes the pacing, with the same hand-over as SetWPM.
func (e *Engine) SetConfig(cfg Config) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.settle()
	e.cfg = cfg.normalize()
	e.build()
	if e.part >= len(e.parts[e.pos]) {
		e.part = 0
	}
	e.signal()
}

// Grow swaps in a document whose words begin with the current document's words,
// as when a followed conversation gains turns. The position, the part and the
// share of the word's delay already spent stay as they were; the word's own
// delay may differ, as the last word of a text is held longer than one with
// words after it. It never touches a document in place, so the caller keeps
// handing in new ones.
func (e *Engine) Grow(d *doc.Document) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.settle()
	e.doc = d
	e.build()
	e.pos = min(e.pos, d.WordCount())
	if e.part >= len(e.parts[e.pos]) {
		e.part = 0
	}
	e.signal()
}

// Seek moves to pos, clamped to 0..WordCount. The word there gets its whole delay.
func (e *Engine) Seek(pos int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pos = min(max(pos, 0), e.doc.WordCount())
	e.part = 0
	e.frac = 1
	e.waiting = false
	e.signal()
}

// Remaining says what is left from pos, counting the word at pos in full.
// Positions outside the text are clamped. At the end nothing is left.
func (e *Engine) Remaining(pos int) Left {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.doc.WordCount()
	pos = min(max(pos, 0), n)
	blocks := e.blocksFrom[pos]
	return Left{
		Words:  n - pos,
		Blocks: blocks,
		Time:   e.cum[n] - e.cum[pos] + time.Duration(blocks)*e.cfg.BlockEstimate,
	}
}

// Next waits out the delay of the word at the current position, then moves to the
// next word and returns the new position. A word shown in parts is left one part
// per call, returning the same position until its last part is done. done is true
// once the position is the end of the text; at the end Next returns at once
// without moving.
//
// An open document has no end yet, so Next never moves past its last word: when
// that word's delay is spent it returns ErrAtHead.
//
// If ctx is cancelled, Next returns ctx.Err() with the position unchanged and
// remembers how much of the word's delay was spent, so a later Next carries on
// from there.
func (e *Engine) Next(ctx context.Context) (pos int, done bool, err error) {
	e.mu.Lock()
	select { // forget a signal sent while nobody was waiting
	case <-e.wake:
	default:
	}
	for {
		n := e.doc.WordCount()
		if e.pos >= n {
			pos, open := e.pos, e.doc.Open()
			e.mu.Unlock()
			if open {
				return pos, false, ErrAtHead
			}
			return pos, true, nil
		}
		full := e.delays[e.pos]
		parts := e.parts[e.pos]
		if parts != nil {
			full = parts[e.part]
		}
		wait := time.Duration(math.Round(e.frac * float64(full)))
		e.waiting, e.waitFull, e.waitStart = true, full, e.clock.Now()
		timer := e.clock.NewTimer(wait)
		e.mu.Unlock()

		select {
		case <-timer.C():
			e.mu.Lock()
			select {
			case <-e.wake: // the position or speed changed as the timer fired: wait again
				continue
			default:
			}
			e.waiting = false
			e.frac = 1
			if e.part+1 < len(parts) {
				e.part++
				pos = e.pos
				e.mu.Unlock()
				return pos, false, nil
			}
			e.part = 0
			if e.pos+1 >= n && e.doc.Open() {
				e.frac = 0
				pos = e.pos
				e.mu.Unlock()
				return pos, false, ErrAtHead
			}
			e.pos++
			pos, done = e.pos, e.pos >= n
			e.mu.Unlock()
			return pos, done, nil
		case <-e.wake:
			timer.Stop()
			e.mu.Lock()
		case <-ctx.Done():
			timer.Stop()
			e.mu.Lock()
			e.settle()
			pos = e.pos
			e.mu.Unlock()
			return pos, false, ctx.Err()
		}
	}
}

// settle takes the time spent on the wait in progress off frac and ends the wait.
// The caller holds mu.
func (e *Engine) settle() {
	if !e.waiting {
		return
	}
	e.waiting = false
	if e.waitFull <= 0 {
		e.frac = 0
		return
	}
	spent := float64(e.clock.Now().Sub(e.waitStart)) / float64(e.waitFull)
	e.frac = math.Max(0, e.frac-spent)
}

func (e *Engine) signal() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}
