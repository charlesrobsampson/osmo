package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// runIn runs osmo args with HOME-like and XDG variables pointing into a temp dir.
func runIn(t *testing.T, home string, vars map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	f := newFakeEnv(vars, true)
	f.env.home = func() (string, error) { return home, nil }
	var out, errOut bytes.Buffer
	code = runWith(args, &out, &errOut, f.env)
	return code, out.String(), errOut.String()
}

func TestInitAndCheck(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "osmo", "config.json")

	steps := []struct {
		name     string
		args     []string
		before   func(t *testing.T)
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{name: "check with no file", args: []string{"config", "check"}, wantOut: "no config file at " + path},
		{name: "init writes", args: []string{"init"}, wantOut: "wrote " + path},
		{name: "check is ok", args: []string{"config", "check"}, wantOut: path + ": ok"},
		{name: "init again refuses", args: []string{"init"}, wantCode: 1, wantErr: path + " already exists; not overwriting"},
		{name: "check names file line and key", args: []string{"config", "check"},
			before:   func(t *testing.T) { write2(t, path, "{\n  // speed\n  \"wpm\": 9999\n}\n") },
			wantCode: 1, wantErr: path + ":3: wpm: 9999 is out of range"},
		{name: "check reports a clash in the keys section", args: []string{"config", "check"},
			before:   func(t *testing.T) { write2(t, path, `{"keys": {"bind": {"play_pause": ["q"]}}}`) },
			wantCode: 1, wantErr: path + `: keys: key clashes: "q" is bound to both`},
		{name: "check reports a key the reader cannot read", args: []string{"config", "check"},
			before:   func(t *testing.T) { write2(t, path, `{"keys": {"preset": "vim", "bind": {"quit": ["Ctrl+Q"]}}}`) },
			wantCode: 1, wantErr: path + `: keys: bind quit: "Ctrl+Q" is not a key osmo reads`},
		{name: "check reports an unknown preset", args: []string{"config", "check"},
			before:   func(t *testing.T) { write2(t, path, `{"keys": {"preset": "emacs"}}`) },
			wantCode: 1, wantErr: path + `: keys: unknown preset "emacs"`},
		{name: "check accepts a good keys section", args: []string{"config", "check"},
			before:  func(t *testing.T) { write2(t, path, `{"keys": {"preset": "vim", "bind": {"faster": []}}}`) },
			wantOut: path + ": ok"},
		{name: "restore the bad file for the next step", args: []string{"config", "check"},
			before:   func(t *testing.T) { write2(t, path, "{\n  // speed\n  \"wpm\": 9999\n}\n") },
			wantCode: 1, wantErr: path + ":3: wpm: 9999 is out of range"},
		{name: "init leaves the bad file", args: []string{"init"}, wantCode: 1, wantErr: "already exists"},
		{name: "config alone", args: []string{"config"}, wantCode: 2, wantErr: "osmo config check"},
		{name: "init with an argument", args: []string{"init", "x"}, wantCode: 2, wantErr: "osmo init"},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			if s.before != nil {
				s.before(t)
			}
			code, out, errOut := runIn(t, home, nil, s.args...)
			if code != s.wantCode || !strings.Contains(out, s.wantOut) || !strings.Contains(errOut, s.wantErr) {
				t.Errorf("code %d, stdout %q, stderr %q; want code %d, stdout with %q, stderr with %q", code, out, errOut, s.wantCode, s.wantOut, s.wantErr)
			}
		})
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "9999") {
		t.Errorf("init overwrote the file: %q", b)
	}
}

func TestInitFollowsXDGConfigHome(t *testing.T) {
	xdg, home := t.TempDir(), t.TempDir()
	code, out, errOut := runIn(t, home, map[string]string{"XDG_CONFIG_HOME": xdg}, "init")
	want := filepath.Join(xdg, "osmo", "config.json")
	if code != 0 || out != "wrote "+want+"\n" || errOut != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); err == nil {
		t.Error("wrote under the home directory as well")
	}
}

func TestDocumentNamedInitStillOpens(t *testing.T) {
	dir := t.TempDir()
	write2(t, filepath.Join(dir, "init"), "some words here\n")
	t.Chdir(dir)
	f := newFakeEnv(nil, true)
	var out, errOut bytes.Buffer
	if code := runWith([]string{"./init"}, &out, &errOut, f.env); code != 0 || f.runs != 1 {
		t.Fatalf("code %d, runs %d, stderr %q", code, f.runs, errOut.String())
	}
}

// The config package keeps its own names so it knows nothing of the reader;
// this keeps them equal to the reader's.
func TestConfigMatchesTheReader(t *testing.T) {
	c := config.Default()
	d := timing.DefaultConfig()
	if c.WPM != d.WPM || c.CommaMult != d.CommaMult || c.SentenceMult != d.SentenceMult ||
		c.ParagraphMult != d.ParagraphMult || c.LongWordLen != d.LongWordLen ||
		c.LongWordMult != d.LongWordMult || c.PartLen != d.PartLen ||
		c.BlockSeconds != d.BlockEstimate.Seconds() {
		t.Errorf("timing defaults differ: config %+v, timing %+v", c, d)
	}
	if long, err := tui.ParseLong(c.Long); err != nil || long != tui.LongTicker {
		t.Errorf("long default %q: %v", c.Long, err)
	}
	if c.LongLen != tui.DefaultLongLen {
		t.Errorf("long_len default %d, reader %d", c.LongLen, tui.DefaultLongLen)
	}
	if c.SaveSeconds != tui.DefaultSaveEvery.Seconds() {
		t.Errorf("save_seconds default %v, reader %v", c.SaveSeconds, tui.DefaultSaveEvery)
	}
	if layout.PresetIndex(c.Preset) < 0 || c.Preset != layout.DefaultPreset {
		t.Errorf("preset default %q", c.Preset)
	}
	for _, kind := range []string{c.BlockTable, c.BlockCode, c.BlockImage, c.BlockDiagram} {
		if m, err := tui.ParseBlockMode(kind); err != nil || m != tui.BlockPause {
			t.Errorf("block default %q: %v", kind, err)
		}
	}
	if timing.MinWPM != 1 || timing.MaxWPM != 2000 {
		t.Errorf("wpm limits are %d..%d; config says 1..2000", timing.MinWPM, timing.MaxWPM)
	}
	for _, p := range layout.Presets() {
		if _, err := config.Parse([]byte(`{"preset": "` + p.Name + `"}`)); err != nil {
			t.Errorf("preset %s is not accepted: %v", p.Name, err)
		}
	}
	for _, l := range []tui.Long{tui.LongTicker, tui.LongSplit, tui.LongWhole} {
		if _, err := config.Parse([]byte(`{"long": "` + l.String() + `"}`)); err != nil {
			t.Errorf("long %s is not accepted: %v", l, err)
		}
	}
}

func write2(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
