// Package hold detects "hold j or k to read".
//
// A Hold is a pure state machine. The caller feeds it key Events and calls
// Tick regularly; time comes from an injected Clock, so there are no timers or
// goroutines inside and tests run on a fake clock.
//
// Two modes exist. In Protocol mode the terminal reports press, repeat and
// release (kitty keyboard protocol): reading starts on press and stops on
// release. In heuristic mode only key bytes arrive, so a press cannot be told
// from a repeat: the first byte reads one word, and continuous reading starts
// when the same key arrives again before StartGap has passed (the OS repeat
// delay precedes the first repeat). Reading then stops once no byte has
// arrived for Timeout. Two quick taps inside StartGap therefore look like the
// start of a hold; the hold ends Timeout after the last tap.
//
// Contract for callers. Feed and Tick return an Action; Reading and Direction
// are the source of truth and work the same in both modes:
//
//   - Step: read one word in Action.Dir now. Returned for a press, and for a
//     direction change (see below).
//   - Begin: heuristic mode only; the first repeat confirmed a hold. In
//     Protocol mode Reading is already true after the press Step, and Begin is
//     never returned.
//   - Stop: continuous reading ended (release, timeout, silence or Reset).
//
// While Reading is true, read continuously in the direction Direction returns,
// asking it on every pace tick. A direction change during a hold keeps Reading
// true, returns Step in the new direction and never returns Stop: the new key
// takes over at once in both modes. A late release of the old key is ignored.
// Presses with Ctrl, Alt, Shift or Super held are ignored; a release or repeat
// of the key being held still counts when a modifier was pressed meanwhile.
package hold

import "time"

// Clock supplies the current time.
type Clock interface{ Now() time.Time }

// Kind is the type of key event.
type Kind int

const (
	Press Kind = iota
	Repeat
	Release
)

// Event is one key event. Key is the Unicode code point of the key.
type Event struct {
	Key  rune
	Kind Kind
	Mods Mods
}

// Mods are modifier keys held during an event (the kitty modifier bits).
type Mods uint8

const (
	Shift Mods = 1 << iota
	Alt
	Ctrl
	Super
)

// modMask selects the modifiers that matter; caps and num lock are dropped.
const modMask = Shift | Alt | Ctrl | Super

// Dir is the reading direction.
type Dir int

const (
	Forward Dir = iota + 1
	Back
)

// ActionKind says what the caller should do.
type ActionKind int

const (
	None ActionKind = iota
	// Step: read one word in Dir now (a press, or a direction change).
	Step
	// Begin: continuous reading in Dir has begun (heuristic mode, first repeat).
	Begin
	// Stop: continuous reading has ended.
	Stop
)

// Action is the result of Feed or Tick. The zero value means nothing to do.
type Action struct {
	Kind ActionKind
	Dir  Dir
}

// Config configures a Hold. Zero fields take defaults.
type Config struct {
	Forward, Back rune          // default 'j' and 'k'
	Protocol      bool          // release events are reported
	Timeout       time.Duration // heuristic: max gap between repeats; default 120ms
	StartGap      time.Duration // heuristic: max gap before the first repeat; default 600ms
	// MaxSilence is a safety net in Protocol mode against a lost release
	// (focus change, multiplexer): a hold with no event for this long stops.
	// Default 2s; negative disables it. Repeats arrive every 30-50ms, but the
	// first one follows the OS repeat delay, so keep it generous.
	MaxSilence time.Duration
}

type state int

const (
	idle    state = iota
	pending       // heuristic: pressed once, waiting for a first repeat
	holding
)

// Hold is the detector.
type Hold struct {
	cfg   Config
	clock Clock
	st    state
	dir   Dir
	key   rune
	last  time.Time
}

// New returns a Hold using clock for all time.
func New(cfg Config, clock Clock) *Hold {
	if cfg.Forward == 0 {
		cfg.Forward = 'j'
	}
	if cfg.Back == 0 {
		cfg.Back = 'k'
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 120 * time.Millisecond
	}
	if cfg.StartGap <= 0 {
		cfg.StartGap = 600 * time.Millisecond
	}
	if cfg.MaxSilence == 0 {
		cfg.MaxSilence = 2 * time.Second
	}
	return &Hold{cfg: cfg, clock: clock}
}

// Reading reports whether continuous reading is in progress.
func (h *Hold) Reading() bool { return h.st == holding }

// Direction returns the current direction and whether a key is active.
func (h *Hold) Direction() (Dir, bool) { return h.dir, h.st != idle }

func (h *Hold) dirOf(k rune) (Dir, bool) {
	switch k {
	case h.cfg.Forward:
		return Forward, true
	case h.cfg.Back:
		return Back, true
	}
	return 0, false
}

// Feed handles one event.
func (h *Hold) Feed(e Event) Action {
	d, ok := h.dirOf(e.Key)
	if !ok {
		return Action{}
	}
	now := h.clock.Now()
	if e.Mods&modMask != 0 {
		// A modified press is a different key chord and is ignored. But the
		// release or repeat of the key being held may carry a modifier the
		// user pressed meanwhile, and must still reach the held key.
		if !h.cfg.Protocol || e.Kind == Press || h.st == idle || h.key != e.Key {
			return Action{}
		}
	}
	if h.cfg.Protocol {
		return h.feedProtocol(e, d, now)
	}
	if e.Kind == Release {
		return Action{} // heuristic mode never relies on releases
	}
	return h.feedHeuristic(d, e.Key, now)
}

func (h *Hold) feedProtocol(e Event, d Dir, now time.Time) Action {
	switch e.Kind {
	case Release:
		if h.st != idle && h.key == e.Key {
			h.st = idle
			return Action{Stop, d}
		}
	case Press:
		h.st, h.dir, h.key, h.last = holding, d, e.Key, now
		return Action{Step, d}
	case Repeat:
		if h.st == idle || h.key != e.Key {
			// A repeat with no matching press: treat as a press.
			h.st, h.dir, h.key = holding, d, e.Key
			h.last = now
			return Action{Step, d}
		}
		h.last = now
	}
	return Action{}
}

func (h *Hold) feedHeuristic(d Dir, key rune, now time.Time) Action {
	if h.st == holding && h.key != key {
		// Direction change during a hold: the new key takes over at once.
		h.dir, h.key, h.last = d, key, now
		return Action{Step, d}
	}
	if h.st != idle && h.key != key {
		h.st = idle // pending on the old key: the new key starts afresh
	}
	switch h.st {
	case idle:
		h.st, h.dir, h.key, h.last = pending, d, key, now
		return Action{Step, d}
	case pending:
		if now.Sub(h.last) > h.cfg.StartGap {
			h.last = now
			return Action{Step, d}
		}
		h.st, h.last = holding, now
		return Action{Begin, d}
	default:
		h.last = now
		return Action{}
	}
}

// Tick applies timeouts. Call it regularly (for example on every frame).
func (h *Hold) Tick() Action {
	if h.st == idle {
		return Action{}
	}
	gap := h.clock.Now().Sub(h.last)
	if h.cfg.Protocol {
		if h.cfg.MaxSilence > 0 && gap >= h.cfg.MaxSilence {
			h.st = idle
			return Action{Stop, h.dir}
		}
		return Action{}
	}
	switch h.st {
	case pending:
		if gap >= h.cfg.StartGap {
			h.st = idle
		}
	case holding:
		if gap >= h.cfg.Timeout {
			h.st = idle
			return Action{Stop, h.dir}
		}
	}
	return Action{}
}

// Reset ends any hold, for example on focus loss. It returns Stop if reading
// was in progress.
func (h *Hold) Reset() Action {
	was := h.st == holding
	d := h.dir
	h.st = idle
	if was {
		return Action{Stop, d}
	}
	return Action{}
}
