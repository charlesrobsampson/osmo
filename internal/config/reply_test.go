package config

import (
	"strings"
	"testing"
)

func TestReplyRole(t *testing.T) {
	tests := []struct {
		name, file, want, errText string
	}{
		{"default is user", `{}`, "user", ""},
		{"a thread role", `{"reply": {"role": "charles"}}`, "charles", ""},
		{"next to other settings", `{"wpm": 200, "reply": {"role": "boss"}, "follow": {"show": "all"}}`, "boss", ""},
		{"not text", `{"reply": {"role": 3}}`, "", "want text"},
		{"unknown setting", `{"reply": {"colour": "x"}}`, "", "unknown key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.file))
			if tt.errText != "" {
				if e, ok := err.(*Error); !ok || !strings.Contains(e.Msg, tt.errText) {
					t.Fatalf("error %#v, want %q", err, tt.errText)
				}
				return
			}
			if err != nil || cfg.ReplyRole != tt.want {
				t.Fatalf("role %q, err %v; want %q", cfg.ReplyRole, err, tt.want)
			}
		})
	}
	if cfg, err := Set(Default(), "reply.role", "charles"); err != nil || cfg.ReplyRole != "charles" {
		t.Fatalf("Set: %q, %v", cfg.ReplyRole, err)
	}
	if v, err := Get(Default(), "reply.role"); err != nil || v != "user" {
		t.Fatalf("Get: %q, %v", v, err)
	}
}
