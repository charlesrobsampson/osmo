package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

const timedThread = "=== user time=2026-01-01T09:05:00Z ===\nhello there\n=== agent ===\nhi back\n"

func TestFollowShowsTurnTimesAsConfigured(t *testing.T) {
	tests := []struct {
		name     string
		config   string
		keys     string
		wantTree bool
		wantChat bool
	}{
		{"default", "", "t", true, false},
		{"speaker label shows it in the reader too", `{"follow": {"speaker": "label"}}`, "t", true, true},
		{"config off", `{"follow": {"speaker": "label", "timestamps": "off"}}`, "t", false, false},
		{"key flips an off config on", `{"follow": {"speaker": "label", "timestamps": "off"}}`, "tgm", true, true},
		{"key flips the default off", `{"follow": {"speaker": "label"}}`, "tgm", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.config != "" {
				if err := os.MkdirAll(filepath.Join(dir, "osmo"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "osmo", "config.json"), []byte(tt.config), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": dir}, true)
			f.env.clock = timing.NewAutoClock()
			f.env.zone = time.UTC
			var out, errb bytes.Buffer
			if code := runWith([]string{"--follow", write(t, "talk", timedThread)}, &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			var m tea.Model = f.started
			m, _ = m.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
			for _, k := range tt.keys {
				m, _ = m.Update(tea.KeyPressMsg{Code: k, Text: string(k)})
			}
			screen := m.View().Content
			if got := strings.Contains(screen, "09:05 user"); got != tt.wantTree {
				t.Errorf("time in the tree = %v, want %v:\n%s", got, tt.wantTree, screen)
			}
			if got := strings.Contains(screen, "09:05)"); got != tt.wantChat {
				t.Errorf("time beside the speaker = %v, want %v:\n%s", got, tt.wantChat, screen)
			}
		})
	}
}
