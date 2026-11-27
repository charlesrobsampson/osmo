package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// saveText saves snap over a file holding text (none when nil) and returns
// the file after.
func saveText(t *testing.T, text *string, snap Snapshot, parts Part, name string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "osmo", "config.json")
	if text != nil {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(*text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := Save(path, snap, parts, name)
	got, _ := os.ReadFile(path)
	return string(got), err
}

// from is the config in text with change applied: what the reader holds after
// loading the file and :set.
func from(t *testing.T, text string, change func(*Config)) Snapshot {
	t.Helper()
	cfg, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	change(&cfg)
	return Snapshot{Config: cfg}
}

func TestSaveEditsInPlace(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		change func(*Config)
		want   string
	}{
		{"replaces the value and keeps the comments",
			"{\n  // speed\n  \"wpm\": 300, // trailing\n  \"mode\": \"pivot\"\n}\n",
			func(c *Config) { c.WPM = 400 },
			"{\n  // speed\n  \"wpm\": 400, // trailing\n  \"mode\": \"pivot\"\n}\n"},
		{"leaves a value that is already the same as written",
			"{\n  \"wpm\": 3e2,\n  \"mode\": \"pivot\"\n}\n",
			func(c *Config) { c.Mode = "page" },
			"{\n  \"wpm\": 3e2,\n  \"mode\": \"page\"\n}\n"},
		{"adds a key after one with a trailing comment",
			"{\n  \"wpm\": 300 // speed\n}\n",
			func(c *Config) { c.Mode = "page" },
			"{\n  \"wpm\": 300, // speed\n  \"mode\": \"page\"\n}\n"},
		{"adds a key after one with a trailing block comment",
			"{\n  \"wpm\": 300 /* speed */\n}\n",
			func(c *Config) { c.Mode = "page" },
			"{\n  \"wpm\": 300, /* speed */\n  \"mode\": \"page\"\n}\n"},
		{"adds a key to an empty object",
			"{}\n",
			func(c *Config) { c.WPM = 400 },
			"{\n  \"wpm\": 400\n}\n"},
		{"adds a key to an object holding only a comment",
			"{\n  // nothing yet\n}\n",
			func(c *Config) { c.WPM = 400 },
			"{\n  \"wpm\": 400\n  // nothing yet\n}\n"},
		{"adds a key to a group that is there",
			"{\n  \"blocks\": {\n    \"code\": \"skip\"\n  }\n}\n",
			func(c *Config) { c.BlockTable = "skip" },
			"{\n  \"blocks\": {\n    \"code\": \"skip\",\n    \"table\": \"skip\"\n  }\n}\n"},
		{"creates a group that is not there",
			"{\n  \"wpm\": 300\n}\n",
			func(c *Config) { c.BlockCode = "skip" },
			"{\n  \"wpm\": 300,\n  \"blocks\": {\n    \"code\": \"skip\"\n  }\n}\n"},
		{"writes a key that is not there only when it differs from the default",
			"{\n  \"wpm\": 300\n}\n",
			func(c *Config) { c.Mode = "pivot"; c.WPM = 300 },
			"{\n  \"wpm\": 300\n}\n"},
		{"keeps a key that is there when set back to the default",
			"{\n  \"wpm\": 500\n}\n",
			func(c *Config) { c.WPM = 300 },
			"{\n  \"wpm\": 300\n}\n"},
		{"works on a file on one line",
			`{"wpm": 300}`,
			func(c *Config) { c.Mode = "page" },
			"{\"wpm\": 300,\n  \"mode\": \"page\"\n}"},
		{"keeps CRLF files readable",
			"{\r\n  \"wpm\": 300\r\n}\r\n",
			func(c *Config) { c.WPM = 400 },
			"{\r\n  \"wpm\": 400\r\n}\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := saveText(t, &tt.in, from(t, tt.in, tt.change), PartSettings|PartLayout|PartColors, "")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestSaveKeys(t *testing.T) {
	const base = "{\n  \"keys\": {\n    \"bind\": {\n      \"play_pause\": [\"p\"],\n      \"quit\": [\"x\"]\n    }\n  }\n}\n"
	tests := []struct {
		name   string
		in     string
		change func(*Config)
		want   string // "" means check by loading only
	}{
		{"drops the last binding and the comma before it", base,
			func(c *Config) { delete(c.Keys.Bind, "quit") },
			"{\n  \"keys\": {\n    \"bind\": {\n      \"play_pause\": [\"p\"]\n    }\n  }\n}\n"},
		{"drops a binding in the middle with its comma", base,
			func(c *Config) { delete(c.Keys.Bind, "play_pause") },
			"{\n  \"keys\": {\n    \"bind\": {\n      \"quit\": [\"x\"]\n    }\n  }\n}\n"},
		{"drops the only binding", "{\n  \"keys\": {\n    \"bind\": {\n      \"quit\": [\"x\"]\n    }\n  }\n}\n",
			func(c *Config) { delete(c.Keys.Bind, "quit") },
			"{\n  \"keys\": {\n    \"bind\": {\n    }\n  }\n}\n"},
		{"changes a binding", base,
			func(c *Config) { c.Keys.Bind["quit"] = []string{"z", "ctrl+q"} },
			"{\n  \"keys\": {\n    \"bind\": {\n      \"play_pause\": [\"p\"],\n      \"quit\": [\"z\", \"ctrl+q\"]\n    }\n  }\n}\n"},
		{"unbinds an action", base,
			func(c *Config) { c.Keys.Bind["quit"] = []string{} },
			"{\n  \"keys\": {\n    \"bind\": {\n      \"play_pause\": [\"p\"],\n      \"quit\": []\n    }\n  }\n}\n"},
		{"adds a binding", base,
			func(c *Config) { c.Keys.Bind["slower"] = []string{"-"} },
			"{\n  \"keys\": {\n    \"bind\": {\n      \"play_pause\": [\"p\"],\n      \"quit\": [\"x\"],\n      \"slower\": [\"-\"]\n    }\n  }\n}\n"},
		{"creates the keys section", "{\n  \"wpm\": 300\n}\n",
			func(c *Config) { c.Keys = &Keys{Preset: "vim", Bind: map[string][]string{"quit": {"x"}}} },
			""},
		{"changes the preset", "{\n  \"keys\": {\n    \"preset\": \"home\"\n  }\n}\n",
			func(c *Config) { c.Keys.Preset = "vim" },
			"{\n  \"keys\": {\n    \"preset\": \"vim\"\n  }\n}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := from(t, tt.in, func(c *Config) {
				if c.Keys != nil { // the copy is the session's, not the loaded file's
					k := *c.Keys
					k.Bind = map[string][]string{}
					for a, s := range c.Keys.Bind {
						k.Bind[a] = s
					}
					c.Keys = &k
				}
				tt.change(c)
			})
			got, err := saveText(t, &tt.in, snap, PartKeys, "")
			if err != nil {
				t.Fatal(err)
			}
			if tt.want != "" && got != tt.want {
				t.Errorf("got\n%q\nwant\n%q", got, tt.want)
			}
			loaded, err := Parse([]byte(got))
			if err != nil {
				t.Fatalf("saved file does not load: %v\n%s", err, got)
			}
			wantPreset, wantBind := snap.Config.KeyBindings()
			gotPreset, gotBind := loaded.KeyBindings()
			if gotPreset != wantPreset || len(gotBind) != len(wantBind) {
				t.Fatalf("loaded keys %s %v, want %s %v", gotPreset, gotBind, wantPreset, wantBind)
			}
			for a, seqs := range wantBind {
				if !reflect.DeepEqual(append([]string{}, gotBind[a]...), append([]string{}, seqs...)) {
					t.Errorf("%s: %v, want %v", a, gotBind[a], seqs)
				}
			}
		})
	}
}

const allParts = `{
  // keep me
  "wpm": 200,
  "preset": "bare",
  "colors": { "pivot": 9 }, // and me
  "keys": { "bind": { "quit": ["x"] } }
}
`

func TestEachPartWritesOnlyItsPart(t *testing.T) {
	changed := func(c *Config) {
		c.WPM, c.Preset, c.Colors.Pivot = 400, "guided", 33
		c.Colors.TreeNumbers, c.Colors.TreeNumberCurrent = 99, 34
		c.Keys = &Keys{Preset: "home", Bind: map[string][]string{"quit": {"z"}}}
	}
	// each part, and the fields of the loaded file it may change
	tests := []struct {
		name  string
		parts Part
		want  func(*Config)
	}{
		{"layout", PartLayout, func(c *Config) { c.Preset = "guided" }},
		{"colors", PartColors, func(c *Config) {
			c.Colors.Pivot, c.Colors.TreeNumbers, c.Colors.TreeNumberCurrent = 33, 99, 34
		}},
		{"keys", PartKeys, func(c *Config) { c.Keys = &Keys{Preset: "home", Bind: map[string][]string{"quit": {"z"}}} }},
		{"settings", PartSettings, func(c *Config) { c.WPM = 400 }},
		{"all", PartAll, changed},
		{"layout and keys", PartLayout | PartKeys, func(c *Config) {
			c.Preset = "guided"
			c.Keys = &Keys{Preset: "home", Bind: map[string][]string{"quit": {"z"}}}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := allParts
			got, err := saveText(t, &text, from(t, text, changed), tt.parts, "")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "// keep me") || !strings.Contains(got, "// and me") {
				t.Errorf("comments lost:\n%s", got)
			}
			loaded, err := Parse([]byte(got))
			if err != nil {
				t.Fatalf("saved file does not load: %v\n%s", err, got)
			}
			want, _ := Parse([]byte(allParts))
			tt.want(&want)
			if !reflect.DeepEqual(loaded, want) {
				t.Errorf("loaded %+v (keys %+v), want %+v (keys %+v)", loaded, loaded.Keys, want, want.Keys)
			}
		})
	}
}

func TestSaveNamed(t *testing.T) {
	session := func(c *Config) { c.Preset, c.Colors.Pivot, c.WPM = "cockpit", 33, 999 }
	tests := []struct {
		name  string
		in    *string
		parts Part
		label string
		panes []string
		check func(t *testing.T, got Config)
	}{
		{"layout in a new file", nil, PartLayout, "work", []string{"tree", "keys"}, func(t *testing.T, got Config) {
			if want := (Layout{"cockpit", []string{"tree", "keys"}, nil}); got.Named.Layouts["work"].Preset != want.Preset ||
				!reflect.DeepEqual(got.Named.Layouts["work"].Panes, want.Panes) {
				t.Errorf("layout %+v, want %+v", got.Named.Layouts["work"], want)
			}
			if got.Preset != Default().Preset {
				t.Errorf("preset key changed to %s: -n saves the named layout only", got.Preset)
			}
		}},
		{"layout with no panes shown", nil, PartLayout, "bare-ish", []string{}, func(t *testing.T, got Config) {
			if p := got.Named.Layouts["bare-ish"].Panes; p == nil || len(p) != 0 {
				t.Errorf("panes %#v, want an empty list", p)
			}
		}},
		{"theme in an existing file", ptr(allParts), PartColors, "night", nil, func(t *testing.T, got Config) {
			if got.Named.Themes["night"].Pivot != 33 {
				t.Errorf("theme %+v", got.Named.Themes["night"])
			}
			if got.Colors.Pivot != 9 || got.WPM != 200 {
				t.Errorf("the file's own settings changed: pivot %d wpm %d", got.Colors.Pivot, got.WPM)
			}
		}},
		{"layout replaces one with the same name", ptr(`{"layouts": {"work": {"preset": "bare"}}}`), PartLayout, "work", []string{"stats"}, func(t *testing.T, got Config) {
			if l := got.Named.Layouts["work"]; l.Preset != "cockpit" || !reflect.DeepEqual(l.Panes, []string{"stats"}) {
				t.Errorf("layout %+v", l)
			}
		}},
		{"layout beside another", ptr(`{"layouts": {"a": {"preset": "bare"}}}`), PartLayout, "b", nil, func(t *testing.T, got Config) {
			if len(got.Named.Layouts) != 2 || got.Named.Layouts["a"].Preset != "bare" {
				t.Errorf("layouts %+v", got.Named.Layouts)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := ""
			if tt.in != nil {
				text = *tt.in
			}
			snap := from(t, text, session)
			snap.Panes = tt.panes
			got, err := saveText(t, tt.in, snap, tt.parts, tt.label)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := Parse([]byte(got))
			if err != nil {
				t.Fatalf("saved file does not load: %v\n%s", err, got)
			}
			tt.check(t, loaded)
		})
	}
}

func TestSaveRefusals(t *testing.T) {
	tests := []struct {
		name   string
		in     *string
		change func(*Config)
		parts  Part
		label  string
		panes  []string
		want   string
	}{
		{"-n without a part flag", ptr(allParts), nil, 0, "x", nil, "exactly one of -l or -c"},
		{"-n with two part flags", ptr(allParts), nil, PartLayout | PartColors, "x", nil, "exactly one of -l or -c"},
		{"-n with all parts", ptr(allParts), nil, PartAll, "x", nil, "exactly one of -l or -c"},
		{"-n with keys", ptr(allParts), nil, PartKeys, "x", nil, "exactly one of -l or -c"},
		{"-n with settings", ptr(allParts), nil, PartSettings, "x", nil, "exactly one of -l or -c"},
		{"no part at all", ptr(allParts), nil, 0, "", nil, "nothing to save"},
		{"bad name", ptr(allParts), nil, PartLayout, "a b", nil, "name"},
		{"no name given as only spaces", ptr(allParts), nil, PartLayout, " ", nil, "name"},
		{"bad pane", ptr(allParts), nil, PartLayout, "x", []string{"side"}, "pane"},
		{"pane twice", ptr(allParts), nil, PartLayout, "x", []string{"tree", "tree"}, "twice"},
		{"preset not one of the presets", ptr(allParts), func(c *Config) { c.Preset = "huge" }, PartLayout, "", nil, "preset"},
		{"speed out of range", ptr(allParts), func(c *Config) { c.WPM = 0 }, PartSettings, "", nil, "wpm"},
		{"speed out of range, saved with all", ptr(allParts), func(c *Config) { c.WPM = 5000 }, PartAll, "", nil, "wpm"},
		{"color out of range", ptr(allParts), func(c *Config) { c.Colors.Pivot = 300 }, PartColors, "", nil, "colors.pivot"},
		{"color out of range in a named theme", ptr(allParts), func(c *Config) { c.Colors.Pivot = -1 }, PartColors, "t", nil, "colors.pivot"},
		{"mode not one of the modes", ptr(allParts), func(c *Config) { c.Mode = "zoom" }, PartSettings, "", nil, "mode"},
		{"a file that does not load is not written over", ptr("{\n\"wpm\": \"fast\"\n}\n"), nil, PartSettings, "", nil, ":2: wpm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			if err := os.WriteFile(path, []byte(*tt.in), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, _ := Parse([]byte(allParts))
			if tt.change != nil {
				tt.change(&cfg)
			}
			_, err := Save(path, Snapshot{Config: cfg, Panes: tt.panes}, tt.parts, tt.label)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %v, want one holding %q", err, tt.want)
			}
			after, _ := os.ReadFile(path)
			if string(after) != *tt.in {
				t.Errorf("file changed:\n%s", after)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("directory holds %d entries after a refusal, want only the config", len(entries))
			}
		})
	}
}

func TestSaveCreatesFileFromTemplate(t *testing.T) {
	snap := from(t, "", func(c *Config) { c.WPM = 450; c.Colors.Title = 12 })
	got, err := saveText(t, nil, snap, PartAll, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "// osmo configuration.") || !strings.Contains(got, "\"wpm\": 450") {
		t.Errorf("not the template with the change:\n%s", got)
	}
	loaded, err := Parse([]byte(got))
	if err != nil || loaded.WPM != 450 || loaded.Colors.Title != 12 {
		t.Errorf("loads as %+v, %v", loaded, err)
	}
}

func TestSaveReportsWhetherItWrote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(allParts), 0o644); err != nil {
		t.Fatal(err)
	}
	snap := from(t, allParts, func(*Config) {})
	if wrote, err := Save(path, snap, PartAll, ""); err != nil || wrote {
		t.Errorf("nothing changed: wrote %v, err %v", wrote, err)
	}
	snap.Config.WPM = 201
	if wrote, err := Save(path, snap, PartAll, ""); err != nil || !wrote {
		t.Errorf("a change: wrote %v, err %v", wrote, err)
	}
}

func TestSaveFailureLeavesTheOldFileAndNoTemporaryFile(t *testing.T) {
	boom := errors.New("disk full")
	tests := []struct {
		name string
		fsys func(files) files
	}{
		{"sync fails", func(f files) files { f.sync = func(*os.File) error { return boom }; return f }},
		{"rename fails", func(f files) files { f.rename = func(string, string) error { return boom }; return f }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			if err := os.WriteFile(path, []byte(allParts), 0o644); err != nil {
				t.Fatal(err)
			}
			snap := from(t, allParts, func(c *Config) { c.WPM = 999 })
			_, err := saveTo(path, snap, PartAll, "", tt.fsys(osFiles()))
			if !errors.Is(err, boom) {
				t.Fatalf("error %v, want %v", err, boom)
			}
			after, _ := os.ReadFile(path)
			if string(after) != allParts {
				t.Errorf("old file changed:\n%s", after)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("directory holds %d entries, want only the config", len(entries))
			}
		})
	}
}

func TestSaveFailureWithNoOldFileLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "osmo", "config.json")
	fsys := osFiles()
	fsys.rename = func(string, string) error { return errors.New("no") }
	if _, err := saveTo(path, from(t, "", func(c *Config) { c.WPM = 9 }), PartAll, "", fsys); err == nil {
		t.Fatal("want an error")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a config file was left behind")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "osmo")); len(entries) != 0 {
		t.Errorf("%d files left in the config directory", len(entries))
	}
}

func TestSaveWhereTheDirectoryCannotBeMade(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(filepath.Join(blocker, "config.json"), Snapshot{Config: Default()}, PartAll, ""); err == nil {
		t.Fatal("want an error")
	}
}

func TestSaveFollowsASymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "config.json")
	link := filepath.Join(dir, "config.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(allParts), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symlinks here")
	}
	snap := from(t, allParts, func(c *Config) { c.WPM = 777 })
	if _, err := Save(link, snap, PartAll, ""); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v %v", info, err)
	}
	got, _ := os.ReadFile(target)
	if !strings.Contains(string(got), "777") {
		t.Errorf("target not updated:\n%s", got)
	}
	if info, _ := os.Stat(target); info.Mode().Perm() != 0o600 {
		t.Errorf("mode became %v, want 0600", info.Mode().Perm())
	}
}

func TestTakeCopiesOnlyTheParts(t *testing.T) {
	a := Default()
	b := Default()
	b.WPM, b.Preset, b.Colors.Pivot = 999, "pop", 77
	b.Keys = &Keys{Preset: "vim"}
	tests := []struct {
		name  string
		parts Part
		want  func(*Config)
	}{
		{"settings", PartSettings, func(c *Config) { c.WPM = 999 }},
		{"layout", PartLayout, func(c *Config) { c.Preset = "pop" }},
		{"colors", PartColors, func(c *Config) { c.Colors.Pivot = 77 }},
		{"keys", PartKeys, func(c *Config) { c.Keys = b.Keys }},
		{"none", 0, func(*Config) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := a
			tt.want(&want)
			if got := a.Take(b, tt.parts); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestSaveWritesTreeNumbers(t *testing.T) {
	snap := from(t, "", func(c *Config) { c.TreeNumbers = "relative" })
	got, err := saveText(t, nil, snap, PartSettings, "")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Parse([]byte(got))
	if err != nil || loaded.TreeNumbers != "relative" {
		t.Errorf("loads as %q, %v:\n%s", loaded.TreeNumbers, err, got)
	}
}
