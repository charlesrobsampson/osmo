package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

func TestAdaptersSection(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		want    []convo.Mapping
		errLine int
		errKey  string
		errText string
	}{
		{"none", `{}`, nil, 0, "", ""},
		{"one tool", `{"adapters": {"zed": {"role": "meta.who", "text": "body", "id": "n", "tool": "call.name", "user": ["human"], "agent": ["bot"]}}}`,
			[]convo.Mapping{{Name: "zed", Role: "meta.who", Text: "body", ID: "n", Tool: "call.name", User: []string{"human"}, Agent: []string{"bot"}}}, 0, "", ""},
		{"two tools keep the file's order", `{"adapters": {"b": {"role": "r", "text": "t"}, "a": {"role": "r", "text": "t"}}}`,
			[]convo.Mapping{{Name: "b", Role: "r", Text: "t"}, {Name: "a", Role: "r", Text: "t"}}, 0, "", ""},
		{"no role", "{\n  \"adapters\": {\n    \"zed\": {\n      \"text\": \"t\"\n    }\n  }\n}", nil, 3, "adapters.zed", "role"},
		{"no text", `{"adapters": {"zed": {"role": "r"}}}`, nil, 1, "adapters.zed", "text"},
		{"a built-in name", `{"adapters": {"text": {"role": "r", "text": "t"}}}`, nil, 1, "adapters.text", "format"},
		{"a name with spaces", `{"adapters": {"my tool": {"role": "r", "text": "t"}}}`, nil, 1, "adapters.my tool", "letters"},
		{"unknown field", `{"adapters": {"zed": {"role": "r", "text": "t", "color": "x"}}}`, nil, 1, "adapters.zed.color", "unknown key"},
		{"field of the wrong type", `{"adapters": {"zed": {"role": 3, "text": "t"}}}`, nil, 1, "adapters.zed.role", "want text"},
		{"values not a list", `{"adapters": {"zed": {"role": "r", "text": "t", "user": "human"}}}`, nil, 1, "adapters.zed.user", "want a list"},
		{"not an object", `{"adapters": []}`, nil, 1, "adapters", "want an object"},
		{"entry not an object", `{"adapters": {"zed": 3}}`, nil, 1, "adapters.zed", "want an object"},
		{"entry given twice", `{"adapters": {"zed": {"role": "r", "text": "t"}, "zed": {"role": "r", "text": "t"}}}`, nil, 1, "adapters.zed", "given twice"},
		{"field given twice", `{"adapters": {"zed": {"role": "r", "role": "r", "text": "t"}}}`, nil, 1, "adapters.zed.role", "given twice"},
		{"section given twice", `{"adapters": {}, "adapters": {}}`, nil, 1, "adapters", "given twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.file))
			if tt.errLine != 0 {
				e, ok := err.(*Error)
				if !ok || e.Line != tt.errLine || e.Key != tt.errKey || !strings.Contains(e.Msg, tt.errText) {
					t.Fatalf("error %#v, want line %d key %s containing %q", err, tt.errLine, tt.errKey, tt.errText)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cfg.Mappings(), tt.want) {
				t.Fatalf("adapters %+v, want %+v", cfg.Mappings(), tt.want)
			}
		})
	}
}

func TestFollowShow(t *testing.T) {
	tests := []struct {
		name, file, want, errText string
	}{
		{"default", `{}`, "text", ""},
		{"from the file", `{"follow": {"show": "tools"}}`, "tools", ""},
		{"next to patterns", `{"follow": {"patterns": [], "show": "all"}}`, "all", ""},
		{"not one of the values", `{"follow": {"show": "most"}}`, "", "one of text, tools, all"},
		{"not text", `{"follow": {"show": 1}}`, "", "want text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.file))
			if tt.errText != "" {
				if e, ok := err.(*Error); !ok || e.Key != "follow.show" || !strings.Contains(e.Msg, tt.errText) {
					t.Fatalf("error %#v, want key follow.show containing %q", err, tt.errText)
				}
				return
			}
			if err != nil || cfg.FollowShow != tt.want {
				t.Fatalf("show %q, err %v; want %q", cfg.FollowShow, err, tt.want)
			}
		})
	}
}

func TestSetFollowShow(t *testing.T) {
	cfg, err := Set(Default(), "follow.show", "all")
	if err != nil || cfg.FollowShow != "all" {
		t.Fatalf("show %q, err %v", cfg.FollowShow, err)
	}
	if _, err := Set(Default(), "follow.show", "most"); err == nil {
		t.Error("a value that is not text, tools or all was accepted")
	}
}
