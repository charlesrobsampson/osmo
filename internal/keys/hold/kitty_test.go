package hold

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Event
		rest string
	}{
		{"plain", "jk", []Event{{Key: 'j', Kind: Press}, {Key: 'k', Kind: Press}}, ""},
		{"press no event field", "\x1b[106u", []Event{{Key: 'j', Kind: Press}}, ""},
		{"press explicit", "\x1b[106;1:1u", []Event{{Key: 'j', Kind: Press}}, ""},
		{"repeat", "\x1b[106;1:2u", []Event{{Key: 'j', Kind: Repeat}}, ""},
		{"release", "\x1b[107;1:3u", []Event{{Key: 'k', Kind: Release}}, ""},
		{"modifier shift", "\x1b[106;2:1u", []Event{{Key: 'j', Kind: Press, Mods: Shift}}, ""},
		{"ctrl j", "\x1b[106;5u", []Event{{Key: 'j', Kind: Press, Mods: Ctrl}}, ""},
		{"ctrl c release", "\x1b[99;5:3u", []Event{{Key: 'c', Kind: Release, Mods: Ctrl}}, ""},
		{"caps lock dropped", "\x1b[106;65u", []Event{{Key: 'j', Kind: Press}}, ""},
		{"alt legacy", "\x1bj", []Event{{Key: 'j', Kind: Press, Mods: Alt}}, ""},
		{"shifted and base", "\x1b[106:74:106;2:2u", []Event{{Key: 'j', Kind: Repeat, Mods: Shift}}, ""},
		{"text field", "\x1b[106;1:1;106u", []Event{{Key: 'j', Kind: Press}}, ""},
		{"sequence of three", "\x1b[106u\x1b[106;1:2u\x1b[106;1:3u", []Event{{Key: 'j', Kind: Press}, {Key: 'j', Kind: Repeat}, {Key: 'j', Kind: Release}}, ""},
		{"unrelated csi skipped", "\x1b[1;1:3Aj", []Event{{Key: 'j', Kind: Press}}, ""},
		{"incomplete kept", "j\x1b[106;1", []Event{{Key: 'j', Kind: Press}}, "\x1b[106;1"},
		{"lone esc kept", "\x1b", nil, "\x1b"},
		{"split alt utf8", "\x1b\xc3", nil, "\x1b\xc3"},
		{"utf8 rune", "é", []Event{{Key: 'é', Kind: Press}}, ""},
	}
	for _, tt := range tests {
		got, rest := Parse([]byte(tt.in))
		if !reflect.DeepEqual(got, tt.want) || string(rest) != tt.rest {
			t.Errorf("%s: got %v rest %q, want %v rest %q", tt.name, got, rest, tt.want, tt.rest)
		}
	}
}

func TestParseProbeReply(t *testing.T) {
	tests := []struct {
		name            string
		in              string
		supported, done bool
	}{
		{"supported", "\x1b[?0u\x1b[?62;4c", true, true},
		{"supported flags", "\x1b[?11u\x1b[?62c", true, true},
		{"unsupported", "\x1b[?62;4c", false, true},
		{"flags only so far", "\x1b[?0u", true, false},
		{"split flags", "\x1b[?1", false, false},
		{"split da1", "\x1b[?0u\x1b[?62;", true, false},
		{"nothing", "", false, false},
	}
	for _, tt := range tests {
		s, d := ParseProbeReply([]byte(tt.in))
		if s != tt.supported || d != tt.done {
			t.Errorf("%s: got %v,%v want %v,%v", tt.name, s, d, tt.supported, tt.done)
		}
	}
}
