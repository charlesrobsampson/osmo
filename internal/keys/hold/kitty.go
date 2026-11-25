package hold

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Escape sequences for the kitty keyboard protocol.
const (
	// EnableKitty pushes flags 1|2|8: disambiguate escape codes, report event
	// types (press, repeat, release) and report all keys as escape codes.
	EnableKitty = "\x1b[>11u"
	// DisableKitty pops the flags pushed by EnableKitty.
	DisableKitty = "\x1b[<u"
	// QueryKitty asks for the current flags; a supporting terminal answers
	// ESC [ ? flags u. Follow it with QueryDA1 as a sentinel: a terminal
	// that does not support the protocol answers only the DA1 query.
	QueryKitty = "\x1b[?u"
	QueryDA1   = "\x1b[c"
)

// Parse turns terminal input into key events. Plain characters are Press
// events. CSI-u sequences (ESC [ code[:shifted[:base]] ; mods[:event] ... u)
// carry the event type: 1 press (default), 2 repeat, 3 release. Other
// sequences are skipped. An incomplete trailing sequence is returned as rest
// so the caller can prepend it to the next read. A lone trailing ESC is also
// returned as rest, because it may begin a sequence or an Alt chord; a caller
// that wants a real Esc press should flush it after a short timeout, or a
// later key is read as Alt+key.
func Parse(b []byte) (events []Event, rest []byte) {
	for i := 0; i < len(b); {
		if b[i] != 0x1b {
			r, n := utf8.DecodeRune(b[i:])
			if r == utf8.RuneError && n <= 1 && !utf8.FullRune(b[i:]) {
				return events, b[i:]
			}
			events = append(events, Event{Key: r, Kind: Press})
			i += n
			continue
		}
		if i+1 >= len(b) {
			return events, b[i:]
		}
		if b[i+1] != '[' {
			// Legacy Alt chord: ESC then the key.
			r, n := utf8.DecodeRune(b[i+1:])
			if r == utf8.RuneError && n <= 1 && !utf8.FullRune(b[i+1:]) {
				return events, b[i:]
			}
			events = append(events, Event{Key: r, Kind: Press, Mods: Alt})
			i += 1 + n
			continue
		}
		j := i + 2
		for j < len(b) && b[j] >= 0x20 && b[j] <= 0x3f { // parameter and intermediate bytes
			j++
		}
		if j >= len(b) {
			return events, b[i:]
		}
		if b[j] == 'u' {
			if e, ok := parseCSIu(string(b[i+2 : j])); ok {
				events = append(events, e)
			}
		}
		i = j + 1
	}
	return events, nil
}

func parseCSIu(params string) (Event, bool) {
	fields := strings.Split(params, ";")
	code, _, _ := strings.Cut(fields[0], ":")
	n, err := strconv.Atoi(code)
	if err != nil || n <= 0 {
		return Event{}, false
	}
	kind := Press
	var mods Mods
	if len(fields) > 1 {
		m, ev, hasEv := strings.Cut(fields[1], ":")
		if v, err := strconv.Atoi(m); err == nil && v > 1 {
			mods = Mods(v-1) & modMask // wire value is 1 + bitmask; drop lock bits
		}
		if hasEv {
			switch ev {
			case "2":
				kind = Repeat
			case "3":
				kind = Release
			}
		}
	}
	return Event{Key: rune(n), Kind: kind, Mods: mods}, true
}

// ParseProbeReply inspects the accumulated answer to QueryKitty followed by
// QueryDA1. A terminal that supports the protocol answers ESC [ ? flags u
// first; every terminal then answers DA1 as ESC [ ? params c. done is true
// once the DA1 reply has arrived (so no stray reply is left to be read as key
// input); supported reports whether a flags reply came before it. Pass the
// bytes read so far; replies split across reads are handled by calling again
// with more data.
func ParseProbeReply(b []byte) (supported, done bool) {
	for i := 0; i+2 < len(b); i++ {
		if b[i] != 0x1b || b[i+1] != '[' || b[i+2] != '?' {
			continue
		}
		j := i + 3
		for j < len(b) && (b[j] >= '0' && b[j] <= '9' || b[j] == ';' || b[j] == ':') {
			j++
		}
		if j >= len(b) {
			return supported, false // split reply
		}
		switch b[j] {
		case 'u':
			if j > i+3 {
				supported = true
			}
		case 'c':
			return supported, true
		}
		i = j
	}
	return supported, false
}
