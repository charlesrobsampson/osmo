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
		{"plain", "jk", []Event{{'j', Press}, {'k', Press}}, ""},
		{"press no event field", "\x1b[106u", []Event{{'j', Press}}, ""},
		{"press explicit", "\x1b[106;1:1u", []Event{{'j', Press}}, ""},
		{"repeat", "\x1b[106;1:2u", []Event{{'j', Repeat}}, ""},
		{"release", "\x1b[107;1:3u", []Event{{'k', Release}}, ""},
		{"modifier shift", "\x1b[106;2:1u", []Event{{'j', Press}}, ""},
		{"shifted and base", "\x1b[106:74:106;2:2u", []Event{{'j', Repeat}}, ""},
		{"text field", "\x1b[106;1:1;106u", []Event{{'j', Press}}, ""},
		{"sequence of three", "\x1b[106u\x1b[106;1:2u\x1b[106;1:3u", []Event{{'j', Press}, {'j', Repeat}, {'j', Release}}, ""},
		{"unrelated csi skipped", "\x1b[1;1:3Aj", []Event{{'j', Press}}, ""},
		{"incomplete kept", "j\x1b[106;1", []Event{{'j', Press}}, "\x1b[106;1"},
		{"lone esc kept", "\x1b", nil, "\x1b"},
		{"utf8 rune", "é", []Event{{'é', Press}}, ""},
	}
	for _, tt := range tests {
		got, rest := Parse([]byte(tt.in))
		if !reflect.DeepEqual(got, tt.want) || string(rest) != tt.rest {
			t.Errorf("%s: got %v rest %q, want %v rest %q", tt.name, got, rest, tt.want, tt.rest)
		}
	}
}
