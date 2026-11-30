package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/internal/converse"
)

func TestAgentSection(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		want    []converse.Profile
		errLine int
		errKey  string
		errText string
	}{
		{"none", `{}`, nil, 0, "", ""},
		{"a lines profile", `{"agent": {"profiles": {"mine": {"command": ["./bot", "-x"], "protocol": "lines"}}}}`,
			[]converse.Profile{{Name: "mine", Command: []string{"./bot", "-x"}, Protocol: converse.ProtocolLines}}, 0, "", ""},
		{"every field", `{"agent": {"profiles": {"b": {"command": ["b"], "resume": ["-r", "{session}"], "protocol": "adapter", "adapter": "conv", "transcripts": "{home}/b/{project}", "format": "claude-code"}}}}`,
			[]converse.Profile{{Name: "b", Command: []string{"b"}, Resume: []string{"-r", "{session}"}, Protocol: converse.ProtocolAdapter, Adapter: "conv", Transcripts: "{home}/b/{project}", Format: "claude-code"}}, 0, "", ""},
		{"two keep the file's order", `{"agent": {"profiles": {"b": {"command": ["b"], "protocol": "lines"}, "a": {"command": ["a"], "protocol": "lines"}}}}`,
			[]converse.Profile{{Name: "b", Command: []string{"b"}, Protocol: converse.ProtocolLines}, {Name: "a", Command: []string{"a"}, Protocol: converse.ProtocolLines}}, 0, "", ""},
		{"no command", "{\n  \"agent\": {\n    \"profiles\": {\n      \"x\": {\"protocol\": \"lines\"}\n    }\n  }\n}", nil, 4, "agent.profiles.x.command", "want the program"},
		{"unknown protocol", `{"agent": {"profiles": {"x": {"command": ["x"], "protocol": "smoke"}}}}`, nil, 1, "agent.profiles.x.protocol", "stream-json, lines or adapter"},
		{"resume without the session", `{"agent": {"profiles": {"x": {"command": ["x"], "protocol": "lines", "resume": ["--resume"]}}}}`, nil, 1, "agent.profiles.x.resume", "{session}"},
		{"adapter protocol without adapter", `{"agent": {"profiles": {"x": {"command": ["x"], "protocol": "adapter"}}}}`, nil, 1, "agent.profiles.x.adapter", "converts"},
		{"command not a list", `{"agent": {"profiles": {"x": {"command": "x", "protocol": "lines"}}}}`, nil, 1, "agent.profiles.x.command", "want a list"},
		{"protocol not text", `{"agent": {"profiles": {"x": {"command": ["x"], "protocol": 3}}}}`, nil, 1, "agent.profiles.x.protocol", "want text"},
		{"unknown field", `{"agent": {"profiles": {"x": {"command": ["x"], "protocol": "lines", "color": 1}}}}`, nil, 1, "agent.profiles.x.color", "unknown key"},
		{"field twice", `{"agent": {"profiles": {"x": {"command": ["x"], "command": ["y"], "protocol": "lines"}}}}`, nil, 1, "agent.profiles.x.command", "given twice"},
		{"name with spaces", `{"agent": {"profiles": {"my bot": {"command": ["x"], "protocol": "lines"}}}}`, nil, 1, "agent.profiles.my bot", "letters"},
		{"profile twice", `{"agent": {"profiles": {"x": {"command": ["x"], "protocol": "lines"}, "x": {"command": ["x"], "protocol": "lines"}}}}`, nil, 1, "agent.profiles.x", "given twice"},
		{"profile not an object", `{"agent": {"profiles": {"x": 3}}}`, nil, 1, "agent.profiles.x", "want an object"},
		{"profiles not an object", `{"agent": {"profiles": []}}`, nil, 1, "agent.profiles", "want an object"},
		{"unknown key in agent", `{"agent": {"color": {}}}`, nil, 1, "agent.color", "unknown key"},
		{"agent not an object", `{"agent": 3}`, nil, 1, "agent", "want an object"},
		{"section twice", `{"agent": {}, "agent": {}}`, nil, 1, "agent", "given twice"},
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
			if !reflect.DeepEqual(cfg.AgentProfiles(), tt.want) {
				t.Fatalf("profiles %+v, want %+v", cfg.AgentProfiles(), tt.want)
			}
		})
	}
}

func TestAgentProfilesSurviveSaving(t *testing.T) {
	file := "{\n  // mine\n  \"agent\": {\"profiles\": {\"x\": {\"command\": [\"x\"], \"protocol\": \"lines\"}}},\n  \"wpm\": 200\n}\n"
	out, err := saveText(t, &file, from(t, file, func(c *Config) { c.WPM = 400 }), PartAll, "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse([]byte(out))
	if err != nil || len(again.AgentProfiles()) != 1 || again.WPM != 400 || !strings.Contains(out, "// mine") {
		t.Errorf("after saving: %v, %+v\n%s", err, again.AgentProfiles(), out)
	}
}

func TestAgentProperties(t *testing.T) {
	word := rapid.StringMatching(`[a-z./{}-]{1,8}`)
	rapid.Check(t, func(t *rapid.T) {
		p := map[string]any{
			"command":  rapid.SliceOfN(word, 0, 3).Draw(t, "command"),
			"protocol": rapid.SampledFrom([]string{"lines", "stream-json", "adapter", "other"}).Draw(t, "protocol"),
		}
		if rapid.Bool().Draw(t, "resume") {
			p["resume"] = rapid.SliceOfN(word, 0, 3).Draw(t, "resumeWords")
		}
		if rapid.Bool().Draw(t, "adapter") {
			p["adapter"] = word.Draw(t, "adapterCommand")
		}
		src, _ := json.Marshal(map[string]any{"agent": map[string]any{"profiles": map[string]any{"p": p}}})
		cfg, err := Parse(src)
		if err != nil {
			if e, ok := err.(*Error); !ok || e.Line == 0 || !strings.HasPrefix(e.Key, "agent.profiles.p") {
				t.Fatalf("error without a line and key: %#v for %s", err, src)
			}
			return
		}
		profiles := cfg.AgentProfiles()
		if len(profiles) != 1 || profiles[0].Validate() != nil {
			t.Fatalf("Parse accepted what Validate refuses: %+v", profiles)
		}
	})
}
