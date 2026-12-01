package config

import (
	"strings"
	"testing"
)

func TestFollowTimestamps(t *testing.T) {
	tests := []struct {
		name, file, want, errText string
	}{
		{"default is on", `{}`, "on", ""},
		{"off", `{"follow": {"timestamps": "off"}}`, "off", ""},
		{"on next to speaker", `{"follow": {"speaker": "label", "timestamps": "on"}}`, "on", ""},
		{"not one of the values", `{"follow": {"timestamps": "always"}}`, "", "one of on, off"},
		{"not text", `{"follow": {"timestamps": true}}`, "", "want text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.file))
			if tt.errText != "" {
				if e, ok := err.(*Error); !ok || e.Key != "follow.timestamps" || !strings.Contains(e.Msg, tt.errText) {
					t.Fatalf("error %#v, want key follow.timestamps containing %q", err, tt.errText)
				}
				return
			}
			if err != nil || cfg.FollowTimestamps != tt.want {
				t.Fatalf("timestamps %q, err %v; want %q", cfg.FollowTimestamps, err, tt.want)
			}
		})
	}
	if cfg, err := Set(Default(), "follow.timestamps", "off"); err != nil || cfg.FollowTimestamps != "off" {
		t.Fatalf("Set: %q, %v", cfg.FollowTimestamps, err)
	}
}
