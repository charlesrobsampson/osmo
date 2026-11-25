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
// so the caller can prepend it to the next read.
func Parse(b []byte) (events []Event, rest []byte) {
	for i := 0; i < len(b); {
		if b[i] != 0x1b {
			r, n := utf8.DecodeRune(b[i:])
			if r == utf8.RuneError && n <= 1 && !utf8.FullRune(b[i:]) {
				return events, b[i:]
			}
			events = append(events, Event{r, Press})
			i += n
			continue
		}
		if i+1 >= len(b) {
			return events, b[i:]
		}
		if b[i+1] != '[' {
			i++ // lone ESC or Alt-chord: skip the ESC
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
	if len(fields) > 1 {
		if _, ev, ok := strings.Cut(fields[1], ":"); ok {
			switch ev {
			case "2":
				kind = Repeat
			case "3":
				kind = Release
			}
		}
	}
	return Event{Key: rune(n), Kind: kind}, true
}
