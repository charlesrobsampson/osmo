package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseNamed(t *testing.T) {
	tests := []struct {
		name, text string
		want       Named
	}{
		{"layout with panes", `{"layouts": {"work": {"preset": "guided", "panes": ["tree", "keys"]}}}`,
			Named{Layouts: map[string]Layout{"work": {"guided", []string{"tree", "keys"}, nil}}}},
		{"layout without panes keeps the preset's own", `{"layouts": {"a": {"preset": "dash"}}}`,
			Named{Layouts: map[string]Layout{"a": {"dash", nil, nil}}}},
		{"layout with no panes", `{"layouts": {"a": {"preset": "dash", "panes": []}}}`,
			Named{Layouts: map[string]Layout{"a": {"dash", []string{}, nil}}}},
		{"theme keeps defaults for roles left out", `{"themes": {"night": {"pivot": 33}}}`,
			Named{Themes: map[string]Colors{"night": withPivot(33)}}},
		{"both with comments", "{\n// l\n\"layouts\": {\"x_1\": {\"preset\": \"pop\"}},\n/* t */ \"themes\": {\"y-2\": {}}}",
			Named{Layouts: map[string]Layout{"x_1": {"pop", nil, nil}}, Themes: map[string]Colors{"y-2": defaultColors()}}},
		{"empty sections", `{"layouts": {}, "themes": {}}`, Named{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.text))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Named == nil || !reflect.DeepEqual(*cfg.Named, tt.want) {
				t.Errorf("got %+v, want %+v", cfg.Named, tt.want)
			}
		})
	}
}

func withPivot(n int) Colors {
	c := defaultColors()
	c.Pivot = n
	return c
}

func TestParseNamedErrors(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"layouts not an object", `{"layouts": 3}`, ":1: layouts: want an object"},
		{"entry not an object", `{"themes": {"a": 3}}`, ":1: themes.a: want an object"},
		{"bad name", `{"layouts": {"a b": {"preset": "bare"}}}`, ":1: layouts.a b: a name is letters"},
		{"empty name", `{"themes": {"": {}}}`, ":1: themes.: a name is letters"},
		{"duplicate name", "{\"themes\": {\"a\": {},\n\"a\": {}}}", ":2: themes.a: key given twice"},
		{"preset missing", `{"layouts": {"a": {"panes": []}}}`, ":1: layouts.a: preset is missing"},
		{"bad preset", "{\"layouts\": {\"a\": {\n\"preset\": \"huge\"}}}", `:2: layouts.a.preset: "huge" is not one of bare`},
		{"preset not text", `{"layouts": {"a": {"preset": 3}}}`, ":1: layouts.a.preset: want text"},
		{"bad pane", `{"layouts": {"a": {"preset": "bare", "panes": ["side"]}}}`, `:1: layouts.a.panes: "side" is not one of tree, stats, keys`},
		{"pane twice", `{"layouts": {"a": {"preset": "bare", "panes": ["tree", "tree"]}}}`, `:1: layouts.a.panes: "tree" given twice`},
		{"panes not a list", `{"layouts": {"a": {"preset": "bare", "panes": "tree"}}}`, ":1: layouts.a.panes: want a list"},
		{"unknown layout key", `{"layouts": {"a": {"preset": "bare", "size": 1}}}`, ":1: layouts.a.size: unknown key"},
		{"unknown role", `{"themes": {"a": {"blue": 4}}}`, ":1: themes.a.blue: unknown key"},
		{"color out of range", `{"themes": {"a": {"pivot": 300}}}`, ":1: themes.a.pivot: 300 is out of range: must be from 0 to 255"},
		{"-1 only for word", `{"themes": {"a": {"pivot": -1}}}`, ":1: themes.a.pivot: -1 is out of range"},
		{"word may be -1", `{"themes": {"a": {"word": -2}}}`, ":1: themes.a.word: -2 is out of range: must be from -1 to 255"},
		{"sections twice", `{"layouts": {}, "layouts": {}}`, ":1: layouts: key given twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.text))
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("error %v does not start with %q", err, tt.want)
			}
		})
	}
}
