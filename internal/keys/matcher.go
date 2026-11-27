package keys

import "strings"

// Result is what a Matcher made of a key.
type Result int

const (
	NoMatch Result = iota // the key starts nothing; any pending prefix is dropped
	Pending               // a prefix of a longer sequence: more keys are needed
	Match                 // a complete sequence; Feed returns its action
)

// Matcher turns keys into actions one key at a time, holding the prefix of a
// multi-key sequence such as the first g of gg.
// A pending prefix waits for the next key however long that takes; it does
// not expire.
type Matcher struct {
	km      Keymap
	pending string
	typed   int // digits typed so far, waiting for a key
	count   int // the count the last Match was typed with
}

// maxCount keeps a long run of digits from overflowing.
const maxCount = 1_000_000

// NewMatcher returns a matcher over km.
func NewMatcher(km Keymap) *Matcher { return &Matcher{km: km} }

// Reset drops a pending prefix.
func (m *Matcher) Reset() { m.pending, m.typed, m.count = "", 0, 0 }

// Pending reports whether a prefix of a longer sequence has been typed, so the
// next key belongs to it.
func (m *Matcher) Pending() bool { return m.pending != "" }

// Typed is the digits typed and not yet used by a key, or 0 when none. Views
// that read keys before the matcher use it to take their own count.
func (m *Matcher) Typed() int { return m.typed }

// Count is the number typed before the key that last matched, or 0 when none
// was. It is only valid until the next Feed.
func (m *Matcher) Count() int { return m.count }

// Feed handles one key. A key that does not continue the pending prefix drops
// it and is tried again on its own. A complete binding wins over a longer one
// that starts with it.
func (m *Matcher) Feed(key string) (Result, Action) {
	m.count = 0
	res, act := m.feed(key)
	switch res {
	case Match:
		m.count, m.typed = m.typed, 0
	case NoMatch:
		m.typed = 0
	}
	return res, act
}

func (m *Matcher) feed(key string) (Result, Action) {
	if m.pending != "" {
		if res, act := m.try(m.pending + " " + key); res != NoMatch {
			return res, act
		}
		m.pending = ""
	}
	res, act := m.try(key)
	// A digit is a count only when it is not bound itself; 0 cannot start one.
	if res == NoMatch && len(key) == 1 && key[0] >= '0' && key[0] <= '9' && (key[0] > '0' || m.typed > 0) {
		m.typed = min(m.typed*10+int(key[0]-'0'), maxCount)
		return Pending, ""
	}
	return res, act
}

func (m *Matcher) try(seq string) (Result, Action) {
	if a, ok := m.km[seq]; ok {
		m.pending = ""
		return Match, a
	}
	for s := range m.km {
		if strings.HasPrefix(s, seq+" ") {
			m.pending = seq
			return Pending, ""
		}
	}
	m.pending = ""
	return NoMatch, ""
}
