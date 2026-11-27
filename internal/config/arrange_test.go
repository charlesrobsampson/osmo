package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const arrangeFile = `// my osmo
{
  // slow
  "wpm": 250,
  "preset": "cockpit"
}
`

var moved = &Arrangement{Row: []string{"stats", "reader", "tree"}, KeysTop: true, Grow: map[string]int{"tree": 5, "keys": -1}}

func TestParseArrange(t *testing.T) {
	tests := []struct {
		name, text string
		want       *Arrangement
		wantErr    string
	}{
		{"no section is the preset as it is", `{}`, nil, ""},
		{"a moved layout", `{"arrange": {"row": ["stats", "reader", "tree"], "keys_top": true, "grow": {"tree": 5}}}`,
			&Arrangement{Row: []string{"stats", "reader", "tree"}, KeysTop: true, Grow: map[string]int{"tree": 5}}, ""},
		{"the natural order says nothing", `{"arrange": {"row": ["tree", "reader", "stats"]}}`, nil, ""},
		{"an empty object says nothing", `{"arrange": {}}`, nil, ""},
		{"row missing a pane", `{"arrange": {"row": ["reader", "tree"]}}`, nil, "row must list reader, tree, stats once each"},
		{"row with a pane twice", `{"arrange": {"row": ["reader", "tree", "tree"]}}`, nil, "once each"},
		{"unknown pane to grow", `{"arrange": {"grow": {"reader": 3}}}`, nil, `"reader" is not one of tree, stats, keys`},
		{"grow out of range", `{"arrange": {"grow": {"tree": 5000}}}`, nil, "out of range"},
		{"unknown member", `{"arrange": {"colour": 1}}`, nil, "colour"},
		{"not an object", `{"arrange": 3}`, nil, "want an object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.text))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !strings.Contains(err.Error(), "arrange") {
					t.Fatalf("err = %v, want %q naming arrange", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cfg.Arrange, tt.want) {
				t.Errorf("Arrange = %+v, want %+v", cfg.Arrange, tt.want)
			}
		})
	}
}

func TestFilesWrittenBeforeArrangementsStillLoad(t *testing.T) {
	cfg, err := Parse([]byte(Template()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Arrange != nil {
		t.Errorf("the template loads with %+v", cfg.Arrange)
	}
	cfg, err = Parse([]byte(`{"layouts": {"work": {"preset": "guided", "panes": ["tree"]}}}`))
	if err != nil || cfg.Named.Layouts["work"].Arrange != nil {
		t.Errorf("an old named layout loads as %+v, %v", cfg.Named, err)
	}
}

func TestSaveWritesAMovedLayoutAndLoadsItBack(t *testing.T) {
	text := arrangeFile
	snap := Snapshot{Config: Config{Preset: "cockpit", Arrange: moved}}
	tests := []struct {
		name   string
		parts  Part
		layout string // the named layout to look for, if any
	}{
		{"the layout", PartLayout, ""},
		{"everything", PartAll, ""},
		{"a named layout", PartLayout, "work"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := snap
			s.Config = Default()
			s.Config.Preset, s.Config.Arrange = "cockpit", moved
			after, err := saveText(t, &text, s, tt.parts, tt.layout)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse([]byte(after))
			if err != nil {
				t.Fatalf("the result does not load: %v\n%s", err, after)
			}
			have := got.Arrange
			if tt.layout != "" {
				have = got.Named.Layouts[tt.layout].Arrange
				if got.Arrange != nil {
					t.Errorf("a named layout changed the file's own arrangement: %+v", got.Arrange)
				}
			}
			if !reflect.DeepEqual(have, moved) {
				t.Errorf("loaded %+v, saved %+v\n%s", have, moved, after)
			}
			if !strings.Contains(after, "// my osmo") || !strings.Contains(after, "// slow") {
				t.Errorf("comments lost:\n%s", after)
			}
		})
	}
}

func TestSaveTakesAMoveBackOut(t *testing.T) {
	text := arrangeFile
	cfg := Default()
	cfg.Preset, cfg.Arrange = "cockpit", moved
	after, err := saveText(t, &text, Snapshot{Config: cfg}, PartLayout, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Arrange = nil
	after, err = saveText(t, &after, Snapshot{Config: cfg}, PartLayout, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(after, "arrange") {
		t.Errorf("the arrangement is still in the file:\n%s", after)
	}
	if got, err := Parse([]byte(after)); err != nil || got.Arrange != nil {
		t.Errorf("loaded %+v, %v", got.Arrange, err)
	}
}

func TestSavingNothingNewLeavesTheFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.Preset, cfg.Arrange = "cockpit", moved
	if _, err := Save(path, Snapshot{Config: cfg}, PartLayout, ""); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	// zero sizes and the natural order are the same arrangement as none
	again := cfg
	again.Arrange = &Arrangement{Row: []string{"stats", "reader", "tree"}, KeysTop: true, Grow: map[string]int{"tree": 5, "keys": -1, "stats": 0}}
	wrote, err := Save(path, Snapshot{Config: again}, PartLayout, "")
	if err != nil || wrote {
		t.Errorf("wrote = %v, err = %v for the same arrangement", wrote, err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("file changed:\n%s", after)
	}
	cfg.Arrange = nil
	if wrote, _ = Save(path, Snapshot{Config: Config{Preset: "cockpit"}}, PartSettings, ""); wrote {
		t.Error("saving other settings rewrote the layout")
	}
	if got, _ := Load(path); !reflect.DeepEqual(got.Arrange, moved) {
		t.Errorf("a save of other parts lost the arrangement: %+v", got.Arrange)
	}
}

func TestSaveRefusesAnArrangementTheLoaderWouldRefuse(t *testing.T) {
	for name, a := range map[string]*Arrangement{
		"row":        {Row: []string{"reader", "tree"}},
		"grow pane":  {Grow: map[string]int{"reader": 1}},
		"grow range": {Grow: map[string]int{"tree": -2000}},
		"height":     {Height: map[string]int{"tree": 0, "stats": 2000}},
	} {
		t.Run(name, func(t *testing.T) {
			text := arrangeFile
			cfg := Default()
			cfg.Arrange = a
			for _, name := range []string{"", "n"} {
				if _, err := saveText(t, &text, Snapshot{Config: cfg}, PartLayout, name); err == nil || !strings.Contains(err.Error(), "arrange") {
					t.Errorf("name %q: err = %v", name, err)
				}
			}
		})
	}
}

func TestPropArrangementSurvivesSaveAndLoad(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		a := &Arrangement{
			Row:     rapid.SampledFrom([][]string{nil, {"tree", "reader", "stats"}, {"reader", "tree", "stats"}, {"tree", "stats", "reader"}, {"stats", "reader", "tree"}}).Draw(t, "row"),
			KeysTop: rapid.Bool().Draw(t, "top"),
			Grow:    rapid.MapOf(rapid.SampledFrom(growPanes), rapid.IntRange(-maxGrow, maxGrow)).Draw(t, "grow"),
		}
		name := rapid.SampledFrom([]string{"", "mine"}).Draw(t, "name")
		cfg := Default()
		cfg.Preset, cfg.Arrange = "cockpit", a
		path, before := startingFile(t, tempDir(t))
		if _, err := Save(path, Snapshot{Config: cfg}, PartLayout, name); err != nil {
			t.Fatal(err)
		}
		src, _ := os.ReadFile(path)
		after := string(src)
		got, err := Parse(src)
		if err != nil {
			t.Fatalf("does not load: %v\n%s", err, after)
		}
		have := got.Arrange
		if name != "" {
			have = got.Named.Layouts[name].Arrange
		}
		if want := a.normal(); !reflect.DeepEqual(have, want) {
			t.Fatalf("loaded %+v, saved %+v\n%s", have, want, after)
		}
		for _, line := range strings.Split(before, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") && !strings.Contains(after, line) {
				t.Fatalf("comment line lost: %q", line)
			}
		}
	})
}
