package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func TestStartRemovesStaleTempsOfItsOwn(t *testing.T) {
	clock := timing.NewFakeClock()
	clock.Advance(100 * 24 * time.Hour)
	now := clock.Now()
	tests := []struct {
		name string
		file string
		age  time.Duration
		gone bool
	}{
		{"stale own temp", ".osmo-save-x.tmp", 30 * time.Hour, true},
		{"recent own temp", ".osmo-save-y.tmp", time.Hour, false},
		{"stale other name", "osmo-save-z", 30 * time.Hour, false},
		{"stale foreign tmp", "draft.tmp", 30 * time.Hour, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := t.TempDir()
			temp := filepath.Join(stateDir, tt.file)
			os.WriteFile(temp, []byte("x"), 0o600)
			os.Chtimes(temp, now.Add(-tt.age), now.Add(-tt.age))
			f := newFakeEnv(nil, true)
			f.env.store = &state.Store{Dir: stateDir}
			f.env.clock = clock
			configDir := t.TempDir()
			f.env.getenv = func(k string) string {
				if k == "XDG_CONFIG_HOME" {
					return configDir
				}
				return ""
			}
			inConfig := filepath.Join(configDir, "osmo", tt.file)
			os.MkdirAll(filepath.Dir(inConfig), 0o700)
			os.WriteFile(inConfig, []byte("x"), 0o600)
			os.Chtimes(inConfig, now.Add(-tt.age), now.Add(-tt.age))
			var stdout, stderr bytes.Buffer
			if code := runWith([]string{write(t, "a.md", "one two three")}, &stdout, &stderr, f.env); code != 0 {
				t.Fatalf("code %d: %s", code, stderr.String())
			}
			if _, err := os.Stat(temp); os.IsNotExist(err) != tt.gone {
				t.Errorf("state folder: removed = %v, want %v", os.IsNotExist(err), tt.gone)
			}
			if _, err := os.Stat(inConfig); os.IsNotExist(err) != tt.gone {
				t.Errorf("config folder: removed = %v, want %v", os.IsNotExist(err), tt.gone)
			}
			if stdout.Len() != 0 || stderr.Len() != 0 {
				t.Errorf("output %q %q, want none", stdout.String(), stderr.String())
			}
		})
	}
}
