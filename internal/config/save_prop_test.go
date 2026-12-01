package config

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// drawConfig is any config the loader accepts: every setting in range, and
// keys that may or may not have a section.
func drawConfig(t *rapid.T, label string) Config {
	cfg := Default()
	for _, o := range options {
		hi := math.Min(o.max, 1e6)
		switch p := o.ptr(&cfg).(type) {
		case *string:
			if o.enum != nil { // layout and theme name saved sections, and are drawn with those
				*p = rapid.SampledFrom(o.enum).Draw(t, label+o.key)
			}
		case *int:
			*p = rapid.IntRange(int(o.min), int(hi)).Draw(t, label+o.key)
		case *float64:
			*p = rapid.Float64Range(o.min, hi).Draw(t, label+o.key)
		}
	}
	if rapid.Bool().Draw(t, label+"keys section") {
		k := Keys{Preset: rapid.SampledFrom([]string{"home", "vim"}).Draw(t, label+"preset")}
		if rapid.Bool().Draw(t, label+"bind section") {
			k.Bind = map[string][]string{}
			for _, a := range []string{"play_pause", "quit", "slower", "faster"} {
				if rapid.Bool().Draw(t, label+a) {
					k.Bind[a] = rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"a", "b", "x y", "ctrl+c", "space"}), 0, 3, rapid.ID[string]).Draw(t, label+a+" keys")
				}
			}
		}
		cfg.Keys = &k
	}
	return cfg
}

// sameConfig says two configs read the same: a missing keys section is home
// with no bindings, and no keys is the same as an empty list.
func sameConfig(a, b Config) bool {
	norm := func(c Config) Config {
		preset, bind := c.KeyBindings()
		out := map[string][]string{}
		for k, v := range bind {
			out[k] = append([]string{}, v...)
		}
		c.Keys = &Keys{Preset: preset, Bind: out}
		return c
	}
	return reflect.DeepEqual(norm(a), norm(b))
}

func partOfOption(o option) Part {
	switch {
	case o.key == "preset":
		return PartLayout
	case strings.HasPrefix(o.key, colorsGroup+"."):
		return PartColors
	}
	return PartSettings
}

// merge is from with the fields of the parts taken from to.
func merge(from, to Config, parts Part) Config {
	out := from
	for _, o := range options {
		if partOfOption(o)&parts == 0 {
			continue
		}
		switch p := o.ptr(&out).(type) {
		case *string:
			*p = *o.ptr(&to).(*string)
		case *int:
			*p = *o.ptr(&to).(*int)
		case *float64:
			*p = *o.ptr(&to).(*float64)
		}
	}
	if parts&PartKeys != 0 {
		out.Keys = to.Keys
	}
	return out
}

// tempDir is a directory under rapidRoot, which TestMain removes.
func tempDir(t *rapid.T) string {
	dir, err := os.MkdirTemp(rapidRoot, "case-")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func startingFile(t *rapid.T, dir string) (path string, text string) {
	path = filepath.Join(dir, "config.json")
	switch rapid.IntRange(0, 2).Draw(t, "starting file") {
	case 0: // none
	case 1:
		text = Template()
	case 2:
		text = "// mine\n{\n  \"wpm\": 123, // fast\n  \"colors\": {\"pivot\": 5},\n  \"keys\": {\"bind\": {\"quit\": [\"x\"]}}\n}\n"
	}
	if text != "" {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path, text
}

func TestSaveThenLoadReproducesTheSettings(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path, _ := startingFile(t, tempDir(t))
		want := drawConfig(t, "a ")
		if _, err := Save(path, Snapshot{Config: want}, PartAll, ""); err != nil {
			t.Fatalf("Save: %v", err)
		}
		got, err := Load(path)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if !sameConfig(got, want) {
			t.Fatalf("loaded %+v keys %+v, saved %+v keys %+v", got, got.Keys, want, want.Keys)
		}
	})
}

func TestSavingTwiceKeepsTheLaterSettings(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path, _ := startingFile(t, tempDir(t))
		for _, label := range []string{"first ", "second "} {
			want := drawConfig(t, label)
			if _, err := Save(path, Snapshot{Config: want}, PartAll, ""); err != nil {
				t.Fatalf("Save: %v", err)
			}
			got, err := Load(path)
			if err != nil || !sameConfig(got, want) {
				t.Fatalf("%sloaded %+v (%v), saved %+v", label, got, err, want)
			}
		}
	})
}

func TestSavingAPartChangesOnlyThatPart(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path, _ := startingFile(t, tempDir(t))
		before := drawConfig(t, "before ")
		if _, err := Save(path, Snapshot{Config: before}, PartAll, ""); err != nil {
			t.Fatal(err)
		}
		after := drawConfig(t, "after ")
		parts := Part(rapid.IntRange(1, int(PartAll)).Draw(t, "parts"))
		if _, err := Save(path, Snapshot{Config: after}, parts, ""); err != nil {
			t.Fatalf("Save %b: %v", parts, err)
		}
		got, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := merge(before, after, parts); !sameConfig(got, want) {
			t.Fatalf("parts %b: loaded %+v keys %+v, want %+v keys %+v", parts, got, got.Keys, want, want.Keys)
		}
	})
}

func TestSavingKeepsEveryComment(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path := filepath.Join(tempDir(t), "config.json")
		if err := os.WriteFile(path, []byte(Template()), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Save(path, Snapshot{Config: drawConfig(t, "a ")}, PartAll, ""); err != nil {
			t.Fatal(err)
		}
		after, _ := os.ReadFile(path)
		for _, line := range strings.Split(Template(), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") && !strings.Contains(string(after), line) {
				t.Fatalf("comment line lost: %q", line)
			}
		}
	})
}

func TestSavingANamedLayoutOrThemeLeavesTheRest(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path, _ := startingFile(t, tempDir(t))
		before, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		session := drawConfig(t, "session ")
		name := rapid.StringMatching(`[A-Za-z0-9_-]{1,8}`).Draw(t, "name")
		panes := rapid.SliceOfNDistinct(rapid.SampledFrom(Panes), 0, 3, rapid.ID[string]).Draw(t, "panes")
		part := rapid.SampledFrom([]Part{PartLayout, PartColors}).Draw(t, "part")
		if _, err := Save(path, Snapshot{Config: session, Panes: panes}, part, name); err != nil {
			t.Fatalf("Save: %v", err)
		}
		got, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if part == PartLayout {
			if l := got.Named.Layouts[name]; l.Preset != session.Preset || !reflect.DeepEqual(append([]string{}, l.Panes...), append([]string{}, panes...)) {
				t.Fatalf("layout %q is %+v, saved %s %v", name, l, session.Preset, panes)
			}
		} else if got.Named.Themes[name] != session.Colors {
			t.Fatalf("theme %q is %+v, saved %+v", name, got.Named.Themes[name], session.Colors)
		}
		got.Named = before.Named
		if !sameConfig(got, before) {
			t.Fatalf("saving a name changed the file's own settings: %+v, was %+v", got, before)
		}
	})
}

func TestSaveNeverWritesAFileThatDoesNotLoad(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path, text := startingFile(t, tempDir(t))
		cfg := drawConfig(t, "a ")
		// out-of-range values are what a person could type into :set if a host skipped the check
		cfg.WPM = rapid.IntRange(-5, 3000).Draw(t, "wpm")
		cfg.Colors.Pivot = rapid.IntRange(-3, 300).Draw(t, "pivot")
		_, err := Save(path, Snapshot{Config: cfg}, PartAll, "")
		after, _ := os.ReadFile(path)
		if err != nil {
			if string(after) != text {
				t.Fatalf("a refused save changed the file:\n%s", after)
			}
			return
		}
		if _, err := Parse(after); err != nil {
			t.Fatalf("saved a file that does not load: %v\n%s", err, after)
		}
	})
}

func TestSavesThatFailLeaveOnlyTheConfigFile(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path, _ := startingFile(t, tempDir(t))
		for range rapid.IntRange(1, 6).Draw(t, "saves") {
			fsys := osFiles()
			switch rapid.IntRange(0, 2).Draw(t, "failure") {
			case 1:
				fsys.sync = func(*os.File) error { return errors.New("disk full") }
			case 2:
				fsys.rename = func(string, string) error { return errors.New("killed") }
			}
			snap := Snapshot{Config: drawConfig(t, "a ")}
			saveTo(path, snap, PartAll, "", fsys)
		}
		entries, _ := os.ReadDir(filepath.Dir(path))
		for _, e := range entries {
			if e.Name() != "config.json" {
				t.Fatalf("leftover %s", e.Name())
			}
		}
	})
}
