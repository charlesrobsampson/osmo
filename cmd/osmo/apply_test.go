package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// configured is one run of the reader with a config file in a temp
// XDG_CONFIG_HOME and a home directory that fails the test when it is asked for.
type configured struct {
	f      *fakeEnv
	file   string
	code   int
	stdout string
	stderr string
}

func runConfigured(t *testing.T, cfg string, vars map[string]string, args ...string) configured {
	t.Helper()
	dir := t.TempDir()
	c := configured{file: filepath.Join(dir, "osmo", "config.json")}
	if cfg != "" {
		if err := os.MkdirAll(filepath.Dir(c.file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(c.file, []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	all := map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": dir}
	for k, v := range vars {
		all[k] = v
	}
	c.f = newFakeEnv(all, true)
	c.f.env.home = func() (string, error) {
		t.Error("the home directory was read although XDG_CONFIG_HOME is set")
		return "", nil
	}
	var out, errb bytes.Buffer
	c.code = runWith(args, &out, &errb, c.f.env)
	c.stdout, c.stderr = out.String(), errb.String()
	return c
}

// view is what the started reader shows, 70 cells wide.
func (c configured) view(t *testing.T) string {
	t.Helper()
	if c.f.started == nil {
		t.Fatalf("the reader did not start: code %d, stderr %q", c.code, c.stderr)
	}
	m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	return m.View().Content
}

var leftRe = regexp.MustCompile(`(\d+):(\d\d)(?: \+ \d+ blocks?)? left`)

// timeLeft is the time the status line says is left.
func timeLeft(t *testing.T, view string) time.Duration {
	t.Helper()
	m := leftRe.FindStringSubmatch(view)
	if m == nil {
		t.Fatalf("no time left in the view:\n%s", view)
	}
	min, _ := time.ParseDuration(m[1] + "m")
	sec, _ := time.ParseDuration(m[2] + "s")
	return min + sec
}

const clauseText = "alpha; beta: gamma · delta epsilon zeta eta theta\n"

func TestFileClauseTimingChangesTheTimeLeft(t *testing.T) {
	left := func(cfg string) time.Duration {
		return timeLeft(t, runConfigured(t, cfg, nil, write(t, "a.md", clauseText)).view(t))
	}
	base := left(`{"wpm": 60}`)
	if got := left(`{"wpm": 60, "clause_mult": 1}`); got >= base {
		t.Errorf("clause_mult 1 left %v, default %v; want less", got, base)
	}
	if got := left(`{"wpm": 60, "clause_mult": 4}`); got <= base {
		t.Errorf("clause_mult 4 left %v, default %v; want more", got, base)
	}
}

const timedText = "one, two, three. Four five, extraordinary six.\n\nseven eight\n\nnine\n"

func TestFileTimingChangesTheTimeLeft(t *testing.T) {
	base := runConfigured(t, `{"wpm": 60, "long_word_mult": 3}`, nil, write(t, "a.md", timedText))
	baseLeft := timeLeft(t, base.view(t))
	tests := []struct {
		name string
		cfg  string
		want int // -1 less than the base, 1 more, 0 different
	}{
		{"comma", `{"wpm": 60, "long_word_mult": 3, "comma_mult": 1}`, -1},
		{"sentence", `{"wpm": 60, "long_word_mult": 3, "sentence_mult": 1}`, -1},
		{"paragraph", `{"wpm": 60, "long_word_mult": 3, "paragraph_mult": 1}`, -1},
		{"long word off", `{"wpm": 60, "long_word_mult": 3, "long_word_len": 0}`, -1},
		{"long word mult", `{"wpm": 60, "long_word_mult": 6}`, 1},
		{"slower", `{"wpm": 30, "long_word_mult": 3}`, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, nil, write(t, "a.md", timedText))
			got := timeLeft(t, c.view(t))
			switch {
			case tt.want < 0 && got >= baseLeft, tt.want > 0 && got <= baseLeft, tt.want == 0 && got == baseLeft:
				t.Errorf("time left %v with the setting, %v without; want %d", got, baseLeft, tt.want)
			}
		})
	}
}

func TestFileSettingsShowOnScreen(t *testing.T) {
	const path = "cmd/jybe/queue_test.go and more\n"
	tests := []struct {
		name    string
		cfg     string
		vars    map[string]string
		text    string
		want    []string
		notWant []string
	}{
		{"speed", `{"wpm": 600}`, nil, "alpha beta\n", []string{"600 wpm"}, nil},
		{"default speed", ``, nil, "alpha beta\n", []string{"300 wpm"}, nil},
		{"long split", `{"long": "split"}`, nil, path, []string{"cmd/"}, []string{"jybe"}},
		{"long whole", `{"long": "whole"}`, nil, path, []string{"cmd/jybe/queue_test.go"}, []string{"["}},
		{"long len", `{"long_len": 40}`, nil, "internationalization and more\n", []string{"internationalization"}, []string{"["}},
		{"default long len", ``, nil, "internationalization and more\n", []string{"["}, nil},
		{"default long", ``, nil, path, []string{"[cmd/]jybe/queue_test.go"}, nil},
		{"title none", `{"title": "none"}`, nil, "alpha\n", nil, []string{"a.txt"}},
		{"title name", ``, nil, "alpha\n", []string{"a.txt"}, nil},
		{"preset dash", `{"preset": "dash"}`, nil, "alpha beta\n", []string{"speed 300 wpm"}, nil},
		{"preset cockpit", `{"preset": "cockpit"}`, nil, "alpha beta\n", []string{"speed 300 wpm"}, nil},
		{"preset default", ``, nil, "alpha beta\n", []string{"300 wpm"}, []string{"speed"}},
		{"mode ticker", `{"mode": "ticker"}`, nil, "alpha beta gamma\n", []string{"beta", "gamma"}, nil},
		{"mode default", ``, nil, "alpha beta gamma\n", []string{"alpha"}, []string{"beta"}},
		{"table skip", `{"blocks": {"table": "skip"}}`, nil, "| a | b |\n|---|---|\n| 1 | 2 |\n\nafter\n", []string{"after"}, []string{"table"}},
		{"table pause", `{"blocks": {"table": "pause"}}`, nil, "| a | b |\n|---|---|\n| 1 | 2 |\n\nafter\n", []string{"table"}, nil},
		{"code skip", `{"blocks": {"code": "skip"}}`, nil, "```go\nx := 1\n```\n\nafter\n", []string{"after"}, []string{"code"}},
		{"code skip leaves tables", `{"blocks": {"code": "skip"}}`, nil, "| a | b |\n|---|---|\n| 1 | 2 |\n\nafter\n", []string{"table"}, nil},
		{"diagram skip", `{"blocks": {"diagram": "skip"}}`, nil, "```mermaid\ngraph TD\n```\n\nafter\n", []string{"after"}, []string{"diagram"}},
		{"image skip", `{"blocks": {"image": "skip"}}`, nil, "![a picture](pic.png)\n\nafter\n", []string{"after"}, []string{"[image]"}},
		{"image pause", ``, nil, "![a picture](pic.png)\n\nafter\n", []string{"[image - b to view]"}, nil},
		{"color always on a dumb terminal", `{"color": "always"}`, map[string]string{"TERM": "dumb"}, "alpha\n", []string{"\x1b"}, nil},
		{"color never", `{"color": "never"}`, nil, "alpha\n", nil, []string{"\x1b"}},
		{"color auto obeys NO_COLOR", `{"color": "auto"}`, map[string]string{"NO_COLOR": "1"}, "alpha\n", nil, []string{"\x1b"}},
		{"color default", ``, map[string]string{"NO_COLOR": ""}, "alpha\n", []string{"\x1b"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, tt.vars, write(t, "a.txt", tt.text))
			if strings.Contains(tt.name, "table") || strings.Contains(tt.name, "code") ||
				strings.Contains(tt.name, "diagram") || strings.Contains(tt.name, "image") {
				c = runConfigured(t, tt.cfg, tt.vars, write(t, "a.md", tt.text))
			}
			v := c.view(t)
			for _, w := range tt.want {
				if !strings.Contains(v, w) {
					t.Errorf("view lacks %q:\n%s", w, v)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(v, w) {
					t.Errorf("view has %q:\n%s", w, v)
				}
			}
		})
	}
}

func TestFileAltScreen(t *testing.T) {
	tests := []struct {
		name string
		cfg  string
		vars map[string]string
		want bool
	}{
		{"always on a dumb terminal", `{"alt_screen": "always"}`, map[string]string{"TERM": "dumb"}, true},
		{"never", `{"alt_screen": "never"}`, nil, false},
		{"auto on a terminal", `{"alt_screen": "auto"}`, nil, true},
		{"auto on a dumb terminal", ``, map[string]string{"TERM": "dumb"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, tt.vars, write(t, "a.txt", "alpha\n"))
			if got := c.f.started.View().AltScreen; got != tt.want {
				t.Errorf("alt screen %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSettingsMapToTheReader(t *testing.T) {
	cfg := config.Config{
		WPM: 123, CommaMult: 1.1, SentenceMult: 2.2, ParagraphMult: 3.3,
		LongWordLen: 7, LongWordMult: 1.7, PartLen: 11, BlockSeconds: 4.5,
		Long: "split", LongLen: 20, Mode: "scroll", Preset: "cockpit", Title: "none", TreeNumbers: "relative",
		SaveSeconds: 2.5, BlockTable: "skip", BlockCode: "pause", BlockImage: "skip", BlockDiagram: "pause",
	}
	if got, want := timingConfig(cfg), (timing.Config{
		WPM: 123, CommaMult: 1.1, SentenceMult: 2.2, ParagraphMult: 3.3,
		LongWordLen: 7, LongWordMult: 1.7, PartLen: 11, BlockEstimate: 4500 * time.Millisecond,
	}); got != want {
		t.Errorf("timing %+v, want %+v", got, want)
	}
	o := readerOptions(cfg)
	if o.LongLen != 20 || o.Mode != "scroll" || o.Preset != "cockpit" || o.SaveEvery != 2500*time.Millisecond ||
		o.TitleMode == 0 || !o.TreeNumbers || len(o.Blocks) != 4 {
		t.Errorf("reader options %+v", o)
	}
}

func TestFlagBeatsFileBeatsDefault(t *testing.T) {
	const path = "cmd/jybe/queue_test.go and more\n"
	tests := []struct {
		name string
		cfg  string
		args []string
		want string
	}{
		{"default", ``, nil, "[cmd/]jybe"},
		{"file beats default", `{"long": "whole"}`, nil, "cmd/jybe/queue_test.go"},
		{"flag beats file", `{"long": "split"}`, []string{"--long", "whole"}, "cmd/jybe/queue_test.go"},
		{"flag beats file to the default", `{"long": "split"}`, []string{"--long", "ticker"}, "[cmd/]jybe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, nil, append(tt.args, write(t, "a.txt", path))...)
			if v := c.view(t); !strings.Contains(v, tt.want) {
				t.Errorf("view lacks %q:\n%s", tt.want, v)
			}
		})
	}
}

func TestSavedSpeedBeatsFile(t *testing.T) {
	doc := write(t, "a.txt", "alpha beta\n")
	store := &state.Store{Dir: t.TempDir()}
	if err := store.Save(doc, state.Resume{Pos: 0, WPM: 450}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "osmo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "osmo", "config.json"), []byte(`{"wpm": 600}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newFakeEnv(map[string]string{"TERM": "xterm", "XDG_CONFIG_HOME": dir}, true)
	f.env.store = store
	var out, errb bytes.Buffer
	if code := runWith([]string{doc}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if v := viewOf(t, f.started); !strings.Contains(v, "450 wpm") {
		t.Errorf("the saved speed did not win:\n%s", v)
	}
}

func TestBrokenFileRefusesToStart(t *testing.T) {
	tests := []struct {
		name string
		cfg  string
		want []string
	}{
		{"out of range", "{\n  \"wpm\": 0\n}\n", []string{":2:", "wpm"}},
		{"unknown key", "{\n  \"wpm\": 300,\n  \"speed\": 1\n}\n", []string{":3:", "speed", "unknown key"}},
		{"bad value", "{\n  \"mode\": \"fast\"\n}\n", []string{":2:", "mode"}},
		{"syntax", "{\n  \"wpm\": \n}\n", []string{":3:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, nil, write(t, "a.txt", "alpha\n"))
			if c.code != 1 || c.f.runs != 0 {
				t.Fatalf("code %d, started %d times; want 1 and 0; stderr %q", c.code, c.f.runs, c.stderr)
			}
			for _, w := range append(tt.want, c.file) {
				if !strings.Contains(c.stderr, w) {
					t.Errorf("stderr %q lacks %q", c.stderr, w)
				}
			}
			check := runConfigured(t, tt.cfg, nil, "config", "check")
			if want := strings.ReplaceAll(check.stderr, check.file, c.file); c.stderr != want {
				t.Errorf("stderr %q differs from osmo config check: %q", c.stderr, want)
			}
		})
	}
}

func TestBrokenFileDoesNotStopVersionHelpOrNoConfig(t *testing.T) {
	const broken = `{"wpm": 0}`
	tests := []struct {
		name     string
		args     []string
		wantRuns int
	}{
		{"version", []string{"--version"}, 0},
		{"help", []string{"--help"}, 0},
		{"no config", []string{"--no-config", "<doc>"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := tt.args
			if args[len(args)-1] == "<doc>" {
				args = append(args[:len(args)-1:len(args)-1], write(t, "a.txt", "alpha\n"))
			}
			c := runConfigured(t, broken, nil, args...)
			if c.code != 0 || c.f.runs != tt.wantRuns {
				t.Errorf("code %d, started %d times, stderr %q", c.code, c.f.runs, c.stderr)
			}
		})
	}
}

func TestNoConfigIgnoresAValidFile(t *testing.T) {
	c := runConfigured(t, `{"wpm": 600, "long": "split"}`, nil, "--no-config", write(t, "a.txt", "alpha\n"))
	if v := c.view(t); !strings.Contains(v, "300 wpm") {
		t.Errorf("the file was used:\n%s", v)
	}
}

func TestNoHomeIsNotAnError(t *testing.T) {
	tests := []struct {
		name string
		home func() (string, error)
	}{
		{"no home function", nil},
		{"home fails", func() (string, error) { return "", os.ErrNotExist }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(map[string]string{"TERM": "xterm"}, true)
			f.env.home = tt.home
			var out, errb bytes.Buffer
			if code := runWith([]string{write(t, "a.txt", "alpha\n")}, &out, &errb, f.env); code != 0 || f.runs != 1 {
				t.Fatalf("code %d, started %d times, stderr %q", code, f.runs, errb.String())
			}
			if v := viewOf(t, f.started); !strings.Contains(v, "300 wpm") {
				t.Errorf("not the defaults:\n%s", v)
			}
		})
	}
}

func TestConfigFromHomeWhenNoXDG(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "osmo", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"wpm": 600}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newFakeEnv(map[string]string{"TERM": "xterm"}, true)
	f.env.home = func() (string, error) { return home, nil }
	var out, errb bytes.Buffer
	if code := runWith([]string{write(t, "a.txt", "alpha\n")}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if v := viewOf(t, f.started); !strings.Contains(v, "600 wpm") {
		t.Errorf("the file under home was not used:\n%s", v)
	}
}

func TestFileAppliesToPipedText(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "osmo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "osmo", "config.json"), []byte(`{"wpm": 600}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newFakeEnv(map[string]string{"TERM": "xterm", "XDG_CONFIG_HOME": dir}, true)
	f.env.stdin = strings.NewReader("alpha beta\n")
	f.env.stdinData = func() bool { return true }
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if v := viewOf(t, f.started); !strings.Contains(v, "600 wpm") {
		t.Errorf("piped text ignored the file:\n%s", v)
	}
}

func TestFileBarePresetHidesTheStatusWhilePlaying(t *testing.T) {
	tests := []struct {
		cfg     string
		showing bool
	}{
		{`{"preset": "bare"}`, false},
		{`{"preset": "quiet"}`, true},
		{``, true},
	}
	for _, tt := range tests {
		t.Run(tt.cfg, func(t *testing.T) {
			c := runConfigured(t, tt.cfg, nil, write(t, "a.txt", "alpha beta\n"))
			m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
			m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
			if got := strings.Contains(m.View().Content, "wpm"); got != tt.showing {
				t.Errorf("status shown %v while playing, want %v", got, tt.showing)
			}
		})
	}
}
