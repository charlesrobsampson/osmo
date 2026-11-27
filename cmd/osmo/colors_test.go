package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

var escapeRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

// colorsRun runs osmo colors with a config file text ("" for none) and the
// given environment variables.
func colorsRun(t *testing.T, cfg string, vars map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	home := t.TempDir()
	if cfg != "" {
		path := filepath.Join(home, ".config", "osmo", "config.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return runIn(t, home, vars, append([]string{"colors"}, args...)...)
}

// gridNumbers is the numbers of the palette rows, a row a slice.
func gridNumbers(t *testing.T, plain string) [][]int {
	t.Helper()
	var rows [][]int
	for _, line := range strings.Split(plain, "\n") {
		fields := strings.Fields(line)
		row := make([]int, 0, len(fields))
		for _, f := range fields {
			n, err := strconv.Atoi(f)
			if err != nil {
				row = nil
				break
			}
			row = append(row, n)
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

func TestColorsDrawsEveryNumber(t *testing.T) {
	tests := []struct {
		name  string
		cfg   string
		vars  map[string]string
		color bool
	}{
		{"color", "", map[string]string{"TERM": "xterm"}, true},
		{"NO_COLOR", "", map[string]string{"TERM": "xterm", "NO_COLOR": "1"}, false},
		{"dumb terminal", "", map[string]string{"TERM": "dumb"}, false},
		{"config says never", `{"color": "never"}`, map[string]string{"TERM": "xterm"}, false},
		{"config says always", `{"color": "always"}`, map[string]string{"TERM": "dumb"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := colorsRun(t, tt.cfg, tt.vars)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d, stderr %q", code, errOut)
			}
			if got := strings.Contains(out, "\x1b["); got != tt.color {
				t.Errorf("escape codes %v, want %v:\n%q", got, tt.color, out)
			}
			rows := gridNumbers(t, escapeRe.ReplaceAllString(out, ""))
			next := 0
			for i, row := range rows[:16] {
				if len(row) != 16 {
					t.Errorf("row %d has %d numbers, want 16", i, len(row))
				}
				for _, n := range row {
					if n != next {
						t.Fatalf("row %d: got %d, want %d", i, n, next)
					}
					next++
				}
			}
			if next != 256 {
				t.Errorf("the grid ends at %d, want 256 numbers", next)
			}
			if tt.color {
				for n := 0; n < 256; n++ {
					if want := fmt.Sprintf(";48;5;%dm", n); !strings.Contains(out, want) {
						t.Errorf("number %d is not drawn on its own color", n)
					}
				}
			}
		})
	}
}

func TestColorsListsTheRolesInUse(t *testing.T) {
	const cfg = `{"colors": {"pivot": 33, "word": 250, "comment": 99, "frame": 77, "tree_numbers": 66, "tree_number_current": 55}}`
	tests := []struct {
		name  string
		vars  map[string]string
		wants []string
	}{
		{"plain", map[string]string{"TERM": "xterm", "NO_COLOR": "1"},
			[]string{"word 250", "pivot 33", "guide 244", "comment 99", "frame 77", "tree_numbers 66", "tree_number_current 55", "keyword 5"}},
		{"color", map[string]string{"TERM": "xterm"},
			[]string{"\x1b[38;5;33mpivot", "\x1b[38;5;250mword", "\x1b[38;5;99mcomment", "\x1b[38;5;77mframe", "\x1b[38;5;66mtree_numbers", "\x1b[38;5;55mtree_number_current", "\x1b[38;5;244mguide"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, out, _ := colorsRun(t, cfg, tt.vars)
			for _, want := range tt.wants {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
		})
	}
	t.Run("the terminal's own color", func(t *testing.T) {
		_, out, _ := colorsRun(t, "", map[string]string{"TERM": "xterm", "NO_COLOR": "1"})
		if !strings.Contains(out, "word -1 (the terminal's own color)") {
			t.Errorf("word -1 is not explained:\n%s", out)
		}
	})
}

func TestColorsErrors(t *testing.T) {
	tests := []struct {
		name     string
		cfg      string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"extra argument", "", []string{"now"}, 2, "osmo colors"},
		{"out of range in the file", "{\n\"colors\": {\"pivot\": 300}}", nil, 1, "colors.pivot: 300 is out of range: must be from 0 to 255"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := colorsRun(t, tt.cfg, map[string]string{"TERM": "xterm"}, tt.args...)
			if code != tt.wantCode || !strings.Contains(errOut, tt.wantErr) || out != "" {
				t.Errorf("code %d, stdout %q, stderr %q; want code %d, stderr with %q", code, out, errOut, tt.wantCode, tt.wantErr)
			}
		})
	}
}

func TestConfiguredColorsReachTheReader(t *testing.T) {
	const cfg = `{"color": "always", "colors": {"pivot": 33, "status": 22, "title": 23}}`
	view := runConfigured(t, cfg, nil, write(t, "a.md", "alpha beta\n")).view(t)
	for _, want := range []string{"\x1b[1;38;5;33m", "\x1b[38;5;22m", "\x1b[38;5;23m"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%q", want, view)
		}
	}
	plain := runConfigured(t, `{"colors": {"pivot": 33}}`, nil, write(t, "a.md", "alpha beta\n")).view(t)
	if strings.Contains(plain, "\x1b") {
		t.Errorf("NO_COLOR view has escape codes:\n%q", plain)
	}
}

func TestDefaultThemeMatchesTheDefaultConfig(t *testing.T) {
	if got, want := readerOptions(config.Default()).Theme, tui.DefaultTheme(); got != want {
		t.Errorf("the config defaults draw %+v, the reader's own defaults %+v", got, want)
	}
}
