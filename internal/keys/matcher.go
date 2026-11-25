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
}

// NewMatcher returns a matcher over km.
func NewMatcher(km Keymap) *Matcher { return &Matcher{km: km} }

// Reset drops a pending prefix.
func (m *Matcher) Reset() { m.pending = "" }

// Feed handles one key. A key that does not continue the pending prefix drops
// it and is tried again on its own. A complete binding wins over a longer one
// that starts with it.
func (m *Matcher) Feed(key string) (Result, Action) {
	if m.pending != "" {
		if res, act := m.try(m.pending + " " + key); res != NoMatch {
			return res, act
		}
		m.pending = ""
	}
	return m.try(key)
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
