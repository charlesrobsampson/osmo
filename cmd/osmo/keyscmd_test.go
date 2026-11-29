package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

func TestKeysCommand(t *testing.T) {
	tests := []struct {
		name     string
		config   string // empty means no file
		args     []string
		wantCode int
		wantOut  []string
		notOut   []string
		wantErr  []string
	}{
		{name: "no file lists home", wantOut: []string{"preset: home", "no config file", "play_pause", "space", "heading_next"}},
		{name: "block view is listed on b", wantOut: []string{"b  block_view"}},
		{name: "block view moves to B in vim", config: `{"keys": {"preset": "vim"}}`, wantOut: []string{"B  block_view", "b  heading_prev"}},
		{name: "explore is listed", wantOut: []string{"E  explore"}},
		{name: "explore can be rebound", config: `{"keys": {"bind": {"explore": ["ctrl+e"]}}}`,
			wantOut: []string{"ctrl+e  explore"}, notOut: []string{"E  explore"}},
		{name: "vim preset", config: `{"keys": {"preset": "vim"}}`,
			wantOut: []string{"preset: vim", "q, Z Z, ctrl+c", "heading_next"}},
		{name: "rebinding shows at once", config: `{"keys": {"bind": {"play_pause": ["p"]}}}`,
			wantOut: []string{"p  play_pause"}, notOut: []string{"space  play_pause"}},
		{name: "unbound action stays listed", config: `{"keys": {"bind": {"quit": []}}}`,
			wantOut: []string{"(unbound)  quit"}},
		{name: "clash lists both actions and fails", config: `{"keys": {"bind": {"play_pause": ["q"]}}}`,
			wantCode: 1, wantOut: []string{"play_pause", "quit"},
			wantErr: []string{`"q" is bound to both`, "play_pause", "quit"}},
		{name: "prefix clash", config: `{"keys": {"bind": {"search": ["g"]}}}`,
			wantCode: 1, wantErr: []string{`"g" (search) is the start of "g g" (top)`}},
		{name: "unknown preset", config: `{"keys": {"preset": "emacs"}}`,
			wantCode: 1, wantErr: []string{`unknown preset "emacs"`, "home, lefty, thumb, vim"}},
		{name: "unknown action", config: `{"keys": {"bind": {"frob": ["x"]}}}`,
			wantCode: 1, wantErr: []string{`unknown action "frob"`}},
		{name: "config error names file and line", config: "{\n\"keys\": {\"bind\": {\"quit\": \"q\"}}}",
			wantCode: 1, wantErr: []string{"config.json:2: keys.bind.quit: want a list of keys"}},
		{name: "arguments are refused", args: []string{"keys", "x"}, wantCode: 2, wantErr: []string{"osmo keys"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			if tt.config != "" {
				write2(t, filepath.Join(home, ".config", "osmo", "config.json"), tt.config)
			}
			args := tt.args
			if args == nil {
				args = []string{"keys"}
			}
			code, out, errOut := runIn(t, home, nil, args...)
			if code != tt.wantCode {
				t.Errorf("code %d, want %d (stderr %q)", code, tt.wantCode, errOut)
			}
			for _, w := range tt.wantOut {
				if !strings.Contains(out, w) {
					t.Errorf("stdout lacks %q:\n%s", w, out)
				}
			}
			for _, w := range tt.notOut {
				if strings.Contains(out, w) {
					t.Errorf("stdout has %q:\n%s", w, out)
				}
			}
			for _, w := range tt.wantErr {
				if !strings.Contains(errOut, w) {
					t.Errorf("stderr lacks %q: %q", w, errOut)
				}
			}
			if strings.Contains(out+errOut, "\x1b") {
				t.Error("output has escape codes")
			}
		})
	}
}

func TestKeysCommandListsEveryActionOnce(t *testing.T) {
	_, out, _ := runIn(t, t.TempDir(), nil, "keys")
	listed := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && strings.HasPrefix(line, "  ") {
			listed[f[len(f)-1]]++
		}
	}
	for _, a := range keys.Actions() {
		if listed[string(a)] != 1 {
			t.Errorf("%s listed %d times", a, listed[string(a)])
		}
	}
}
