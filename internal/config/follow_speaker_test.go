package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestFollowSpeaker(t *testing.T) {
	tests := []struct {
		name, file, want, errText string
	}{
		{"default is words", `{}`, "words", ""},
		{"label", `{"follow": {"speaker": "label"}}`, "label", ""},
		{"off next to show", `{"follow": {"show": "all", "speaker": "off"}}`, "off", ""},
		{"not one of the values", `{"follow": {"speaker": "loud"}}`, "", "one of words, label, off"},
		{"not text", `{"follow": {"speaker": true}}`, "", "want text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.file))
			if tt.errText != "" {
				if e, ok := err.(*Error); !ok || e.Key != "follow.speaker" || !strings.Contains(e.Msg, tt.errText) {
					t.Fatalf("error %#v, want key follow.speaker containing %q", err, tt.errText)
				}
				return
			}
			if err != nil || cfg.FollowSpeaker != tt.want {
				t.Fatalf("speaker %q, err %v; want %q", cfg.FollowSpeaker, err, tt.want)
			}
		})
	}
	if cfg, err := Set(Default(), "follow.speaker", "label"); err != nil || cfg.FollowSpeaker != "label" {
		t.Fatalf("Set: %q, %v", cfg.FollowSpeaker, err)
	}
}

func TestFollowNames(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		want    map[string]string
		errKey  string
		errText string
	}{
		{"none", `{}`, map[string]string{}, "", ""},
		{"by role", `{"follow": {"names": {"user": "charley", "agent": "claude"}}}`, map[string]string{"user": "charley", "agent": "claude"}, "", ""},
		{"next to patterns", `{"follow": {"patterns": [], "names": {"commodore": "Ada Lovelace"}}}`, map[string]string{"commodore": "Ada Lovelace"}, "", ""},
		{"names keep the default patterns", `{"follow": {"names": {"user": "x"}}}`, map[string]string{"user": "x"}, "", ""},
		{"not an object", `{"follow": {"names": ["a"]}}`, nil, "follow.names", "want an object"},
		{"not text", `{"follow": {"names": {"user": 3}}}`, nil, "follow.names.user", "want text"},
		{"empty name", `{"follow": {"names": {"user": " "}}}`, nil, "follow.names.user", "not be empty"},
		{"line break", `{"follow": {"names": {"user": "a\nb"}}}`, nil, "follow.names.user", "one line"},
		{"empty role", `{"follow": {"names": {"": "a"}}}`, nil, "follow.names", "role"},
		{"role given twice", `{"follow": {"names": {"user": "a", "user": "b"}}}`, nil, "follow.names.user", "given twice"},
		{"names given twice", `{"follow": {"names": {}, "names": {}}}`, nil, "follow.names", "given twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.file))
			if tt.errKey != "" {
				if e, ok := err.(*Error); !ok || e.Key != tt.errKey || !strings.Contains(e.Msg, tt.errText) {
					t.Fatalf("error %#v, want key %s containing %q", err, tt.errKey, tt.errText)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.FollowNames(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("names %v, want %v", got, tt.want)
			}
			if tt.name == "names keep the default patterns" && !reflect.DeepEqual(cfg.FollowPatterns(), defaultFollowPatterns) {
				t.Fatalf("patterns %q, want the defaults", cfg.FollowPatterns())
			}
		})
	}
}

func TestFollowNamesAreACopy(t *testing.T) {
	cfg, err := Parse([]byte(`{"follow": {"names": {"user": "charley"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg.FollowNames()["user"] = "changed"
	if cfg.FollowNames()["user"] != "charley" {
		t.Fatal("FollowNames shares its map")
	}
}

func TestFollowNamesSurviveASave(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		user := rapid.StringMatching(`[A-Za-z0-9 é"\\]{1,12}`).Draw(t, "user")
		quoted, _ := json.Marshal(user)
		file := `{"follow": {"names": {"user": ` + string(quoted) + `}}, "wpm": 200}`
		cfg, err := Parse([]byte(file))
		if strings.TrimSpace(user) == "" {
			if err == nil {
				t.Fatal("a blank name was accepted")
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		out, err := setKey([]byte(file), []string{"wpm"}, "250")
		if err != nil {
			t.Fatal(err)
		}
		again, err := Parse(out)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(again.FollowNames(), cfg.FollowNames()) || again.WPM != 250 {
			t.Fatalf("after a save names %v wpm %d, want %v 250", again.FollowNames(), again.WPM, cfg.FollowNames())
		}
	})
}
