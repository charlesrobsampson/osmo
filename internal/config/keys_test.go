package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestKeysSection(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		wantPreset string
		wantBind   map[string][]string
	}{
		{"no section is home", `{}`, "home", nil},
		{"preset only", `{"keys": {"preset": "vim"}}`, "vim", nil},
		{"bind only", `{"keys": {"bind": {"play_pause": ["space", "p"], "quit": []}}}`, "home",
			map[string][]string{"play_pause": {"space", "p"}, "quit": {}}},
		{"both, with comments", "{\"keys\": {\n// mine\n\"preset\": \"vim\", \"bind\": {\"top\": [\"g g\"]}}, \"wpm\": 200}", "vim",
			map[string][]string{"top": {"g g"}}},
		{"empty section", `{"keys": {}}`, "home", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.text))
			if err != nil {
				t.Fatal(err)
			}
			preset, bind := cfg.KeyBindings()
			if preset != tt.wantPreset || !reflect.DeepEqual(bind, tt.wantBind) {
				t.Errorf("KeyBindings() = %q, %v; want %q, %v", preset, bind, tt.wantPreset, tt.wantBind)
			}
		})
	}
}

func TestKeysSectionErrors(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"not an object", `{"keys": "vim"}`, ":1: keys: want an object"},
		{"unknown key", "{\"keys\": {\n\"layout\": \"vim\"}}", ":2: keys.layout: unknown key"},
		{"preset not text", `{"keys": {"preset": 3}}`, ":1: keys.preset: want text"},
		{"preset empty", `{"keys": {"preset": ""}}`, ":1: keys.preset: want a preset name"},
		{"preset twice", "{\"keys\": {\"preset\": \"vim\",\n\"preset\": \"home\"}}", ":2: keys.preset: key given twice"},
		{"keys twice", "{\"keys\": {},\n\"keys\": {}}", ":2: keys: key given twice"},
		{"bind not an object", `{"keys": {"bind": ["q"]}}`, ":1: keys.bind: want an object"},
		{"bind to text", "{\"keys\": {\"bind\": {\n\"quit\": \"q\"}}}", ":2: keys.bind.quit: want a list of keys"},
		{"bind to null", `{"keys": {"bind": {"quit": null}}}`, ":1: keys.bind.quit: want a list of keys"},
		{"key not text", `{"keys": {"bind": {"quit": [1]}}}`, ":1: keys.bind.quit: want a list of keys"},
		{"action twice", "{\"keys\": {\"bind\": {\"quit\": [],\n\"quit\": []}}}", ":2: keys.bind.quit: key given twice"},
		{"syntax", "{\"keys\": {\"bind\": {\"quit\": [\"q\"\n}}}", ":"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.text))
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("error %v, want one starting with %q", err, tt.want)
			}
		})
	}
}

func TestTemplateExplainsKeys(t *testing.T) {
	text := Template()
	for _, want := range []string{`"keys"`, `"preset"`, `"bind"`, "osmo keys"} {
		if !strings.Contains(text, want) {
			t.Errorf("template does not mention %s", want)
		}
	}
}
