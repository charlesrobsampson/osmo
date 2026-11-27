package tui

import (
	"reflect"
	"slices"
	"testing"
)

func TestParseCommandLine(t *testing.T) {
	tests := []struct {
		line    string
		name    string
		args    []string
		wantErr string
	}{
		{"set wpm=450", "set", []string{"wpm=450"}, ""},
		{":set wpm=450", "set", []string{"wpm=450"}, ""},
		{"  :  set   wpm=450  mode=page ", "set", []string{"wpm=450", "mode=page"}, ""},
		{`set colors.pivot="3"`, "set", []string{"colors.pivot=3"}, ""},
		{`set title='my file'`, "set", []string{"title=my file"}, ""},
		{`set title="say \"hi\""`, "set", []string{`title=say "hi"`}, ""},
		{`map quit ""`, "map", []string{"quit", ""}, ""},
		{"q!", "q!", nil, ""},
		{"q", "q", nil, ""},
		{"", "", nil, ""},
		{":", "", nil, ""},
		{`set title="open`, "", nil, "unterminated quote"},
		{`set a='open`, "", nil, "unterminated quote"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			name, args, err := parseCommandLine(tt.line)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || name != tt.name || !slices.Equal(args, tt.args) {
				t.Fatalf("got %q %q %v, want %q %q", name, args, err, tt.name, tt.args)
			}
		})
	}
}

func TestParseSetArgs(t *testing.T) {
	tests := []struct {
		args    []string
		want    []setItem
		wantErr string
	}{
		{[]string{"wpm=450"}, []setItem{{key: "wpm", value: "450", assign: true}}, ""},
		{[]string{"wpm", "450"}, []setItem{{key: "wpm", value: "450", assign: true}}, ""},
		{[]string{"wpm?"}, []setItem{{key: "wpm"}}, ""},
		{[]string{"wpm"}, []setItem{{key: "wpm"}}, ""},
		{[]string{"wpm=1", "mode?", "mode=page"}, []setItem{
			{key: "wpm", value: "1", assign: true}, {key: "mode"}, {key: "mode", value: "page", assign: true}}, ""},
		{[]string{"wpm="}, []setItem{{key: "wpm", assign: true}}, ""},
		{[]string{"title=a=b"}, []setItem{{key: "title", value: "a=b", assign: true}}, ""},
		{[]string{"=5"}, nil, "no setting name before ="},
		{[]string{"?"}, nil, "no setting name before ?"},
		{nil, nil, "set what? Try :set wpm=400, or :set wpm? to see a value"},
	}
	for _, tt := range tests {
		got, err := parseSetArgs(tt.args)
		if tt.wantErr != "" {
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("%q: error %v, want %q", tt.args, err, tt.wantErr)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q: got %+v, %v; want %+v", tt.args, got, err, tt.want)
		}
	}
}
