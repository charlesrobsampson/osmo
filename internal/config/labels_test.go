package config

import (
	"strings"
	"testing"
)

func TestLabelsSettings(t *testing.T) {
	tests := []struct {
		name, file, errText string
		assume              float64
		keep                string
	}{
		{"defaults: no assuming, text kept", `{}`, "", 0, "on"},
		{"assume after a time", `{"labels": {"assume_right_after": 20}}`, "", 20, "on"},
		{"text off", `{"labels": {"keep_text": "off"}}`, "", 0, "off"},
		{"next to other settings", `{"wpm": 200, "labels": {"keep_text": "off", "assume_right_after": 1.5}, "reply": {"role": "x"}}`, "", 1.5, "off"},
		{"negative time", `{"labels": {"assume_right_after": -1}}`, "must be", 0, ""},
		{"text is not a switch", `{"labels": {"keep_text": "maybe"}}`, "not one of", 0, ""},
		{"unknown setting", `{"labels": {"learn": 1}}`, "unknown key", 0, ""},
		{"not an object", `{"labels": 3}`, "label setting", 0, ""},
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
			if err != nil || cfg.LabelsAssumeRight != tt.assume || cfg.LabelsKeepText != tt.keep {
				t.Fatalf("got %v %q, err %v; want %v %q", cfg.LabelsAssumeRight, cfg.LabelsKeepText, err, tt.assume, tt.keep)
			}
		})
	}
	cfg, err := Set(Default(), "labels.assume_right_after", "30")
	if err != nil || cfg.LabelsAssumeRight != 30 {
		t.Fatalf("Set: %v, %v", cfg.LabelsAssumeRight, err)
	}
	if v, err := Get(Default(), "labels.keep_text"); err != nil || v != "on" {
		t.Fatalf("Get: %q, %v", v, err)
	}
	if !strings.Contains(Template(), "assume_right_after") {
		t.Error("osmo init does not show the setting")
	}
}
