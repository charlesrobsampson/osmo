package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

const labelThread = "=== user id=u1 ===\nCan you remove the cache?\n\n=== agent id=a1 ===\nIt holds 2 GB. Shall I delete it?\n"

// labelRun follows a file with a state directory of its own.
type labelRun struct {
	t     *testing.T
	m     tea.Model
	state string
}

func startLabels(t *testing.T, cfg string, args ...string) *labelRun {
	t.Helper()
	return startLabelsEnv(t, cfg, nil, args...)
}

func startLabelsEnv(t *testing.T, cfg string, vars map[string]string, args ...string) *labelRun {
	t.Helper()
	dir := t.TempDir()
	if cfg != "" {
		if err := os.MkdirAll(filepath.Join(dir, "osmo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "osmo", "config.json"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := &labelRun{t: t, state: filepath.Join(t.TempDir(), "state")}
	if err := os.Mkdir(r.state, 0o700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": dir}
	for k, v := range vars {
		env[k] = v
	}
	f := newFakeEnv(env, true)
	f.env.clock = timing.NewAutoClock()
	f.env.store = &state.Store{Dir: r.state}
	var out, errb bytes.Buffer
	if code := runWith(append([]string{"--follow"}, append(args, write(t, "talk", labelThread))...), &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	r.m, _ = f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	return r
}

func (r *labelRun) press(k string) {
	r.t.Helper()
	var cmd tea.Cmd
	r.m, cmd = r.m.Update(tea.KeyPressMsg{Code: []rune(k)[0], Text: k})
	for cmd != nil {
		var msg tea.Msg = cmd()
		r.m, cmd = r.m.Update(msg)
	}
}

// goToLast puts the reader in the last turn.
func (r *labelRun) goToLast() { r.press("G") }

func (r *labelRun) lines() []map[string]any {
	r.t.Helper()
	b, err := os.ReadFile(filepath.Join(r.state, labelsFile))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		r.t.Fatal(err)
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		var rec map[string]any
		if err := json.Unmarshal([]byte(l), &rec); err != nil {
			r.t.Fatalf("line %q: %v", l, err)
		}
		out = append(out, rec)
	}
	return out
}

func TestLabelFileEndToEnd(t *testing.T) {
	tests := []struct {
		name string
		cfg  string
		keys string
		want []string // label of each line
		text bool
	}{
		{"nothing pressed leaves no file", "", "", nil, false},
		{"reading around leaves no file", "", "Ggl]", nil, false},
		{"right", "", "Gc", []string{"right"}, true},
		{"wrong", "", "Gx", []string{"wrong"}, true},
		{"a key on a turn with no ? writes nothing", "", "x", nil, false},
		{"text kept off", `{"labels": {"keep_text": "off"}}`, "Gc", []string{"right"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := startLabels(t, tt.cfg)
			for _, k := range tt.keys {
				r.press(string(k))
			}
			got := r.lines()
			if len(got) != len(tt.want) {
				t.Fatalf("%d lines, want %d: %v", len(got), len(tt.want), got)
			}
			for i, l := range got {
				if l["label"] != tt.want[i] || l["source"] != "manual" || l["id"] != "a1" {
					t.Errorf("line %v", l)
				}
				text, _ := l["text"].(string)
				if has := strings.Contains(text, "Shall I delete it?"); has != tt.text || strings.Contains(text, "from:") {
					t.Errorf("text %q, want it kept: %v", text, tt.text)
				}
			}
		})
	}
}

func TestLabelFileIsPrivate(t *testing.T) {
	r := startLabels(t, "")
	r.goToLast()
	r.press("c")
	info, err := os.Stat(filepath.Join(r.state, labelsFile))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("mode %v, want 0600", perm)
	}
}

func TestLabelLogHoldsNoText(t *testing.T) {
	r := startLabelsEnv(t, "", map[string]string{"OSMO_LOG": "info"})
	r.goToLast()
	r.press("c")
	log, err := os.ReadFile(filepath.Join(r.state, "osmo.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "label") || !strings.Contains(string(log), "verdict=right") {
		t.Errorf("log %q does not say a label was given", log)
	}
	if strings.Contains(string(log), "Shall I") || strings.Contains(string(log), "cache") {
		t.Errorf("log holds the conversation's text: %q", log)
	}
}
