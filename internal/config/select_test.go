package config

import (
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const savedFile = `{
  "layouts": {
    "work":  {"preset": "guided", "panes": ["tree", "keys"]},
    "bare2": {"preset": "bare", "panes": []},
    "wide":  {"preset": "dash", "arrange": {"rows": [["reader"], ["tree", "stats", "keys"]]}}
  },
  "themes": {"night": {"pivot": 33, "word": 250}, "dusk": {"frame": 99}}
}`

// withSaved is savedFile with extra top-level members.
func withSaved(members string) string {
	return strings.Replace(savedFile, "{\n", "{\n"+members+",\n", 1)
}

func TestFileKeysSelectSavedSections(t *testing.T) {
	tests := []struct {
		name, text string
		check      func(Config) string
	}{
		{"a saved layout", withSaved(`"layout": "work"`), func(c Config) string {
			if l, _ := c.SavedLayout(c.Layout); c.Layout != "work" || c.Preset != "guided" || len(l.Panes) != 2 {
				return "not the layout work"
			}
			return ""
		}},
		{"the key may come before the section", `{"layout": "wide", "layouts": {"wide": {"preset": "dash"}}}`,
			func(c Config) string {
				if c.Preset != "dash" {
					return "preset " + c.Preset
				}
				return ""
			}},
		{"layout beats preset", withSaved(`"preset": "pop", "layout": "work"`), func(c Config) string {
			if c.Preset != "guided" {
				return "preset " + c.Preset
			}
			return ""
		}},
		{"a preset name is a layout", `{"layout": "dash"}`, func(c Config) string {
			if c.Preset != "dash" || c.Layout != "" {
				return "got " + c.Preset + "/" + c.Layout
			}
			return ""
		}},
		{"an empty layout is none", `{"preset": "pop", "layout": ""}`, func(c Config) string {
			if c.Preset != "pop" {
				return "preset " + c.Preset
			}
			return ""
		}},
		{"a saved theme", withSaved(`"theme": "night"`), func(c Config) string {
			if c.Theme != "night" || c.Colors.Pivot != 33 || c.Colors.Word != 250 || c.Colors.Frame != defaultColors().Frame {
				return "colors not the theme night"
			}
			return ""
		}},
		{"theme beats colors", withSaved(`"colors": {"pivot": 5}, "theme": "night"`), func(c Config) string {
			if c.Colors.Pivot != 33 {
				return "pivot not from the theme"
			}
			return ""
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.text))
			if err != nil {
				t.Fatal(err)
			}
			if msg := tt.check(cfg); msg != "" {
				t.Error(msg)
			}
		})
	}
}

func TestUnknownNamesListTheKnownOnes(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"layout in the file", "{\n\n  \"layout\": \"wrk\",\n  \"layouts\": {\"work\": {\"preset\": \"bare\"}, \"a\": {\"preset\": \"pop\"}}\n}",
			`:3: layout: "wrk" is not one of bare, quiet, guided, dash, cockpit, pop, or a saved layout (a, work)`},
		{"layout with none saved", `{"layout": "x"}`, "or a saved layout (none saved; :w -l -n name saves one)"},
		{"theme in the file", "{\n  \"theme\": \"nigth\",\n  \"themes\": {\"night\": {}, \"dusk\": {}}\n}",
			`:2: theme: "nigth" is not a saved theme (dusk, night)`},
		{"theme with none saved", `{"theme": "x"}`, "not a saved theme (none saved; :w -c -n name saves one)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Parse([]byte(tt.text)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestSetSelectsSavedSections(t *testing.T) {
	cfg, err := Parse([]byte(savedFile))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		key, value string
		check      func(Config) bool
		wantErr    string
	}{
		{"layout", "work", func(c Config) bool { return c.Layout == "work" && c.Preset == "guided" }, ""},
		{"layout", "wide", func(c Config) bool { return c.Arrange != nil && len(c.Arrange.Rows) == 2 }, ""},
		{"layout", "pop", func(c Config) bool { return c.Layout == "" && c.Preset == "pop" }, ""},
		{"theme", "night", func(c Config) bool { return c.Theme == "night" && c.Colors.Pivot == 33 }, ""},
		{"theme", "", func(c Config) bool { return c.Theme == "" }, ""},
		{"layout", "nope", nil, "or a saved layout (bare2, wide, work)"},
		{"theme", "nope", nil, "not a saved theme (dusk, night)"},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			got, err := Set(cfg, tt.key, tt.value)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want one containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !tt.check(got) {
				t.Fatalf("Set = %+v, %v", got, err)
			}
		})
	}
}

func TestChangingWhatANameStandsForForgetsTheName(t *testing.T) {
	cfg, _ := Parse([]byte(savedFile))
	cfg, _ = Set(cfg, "layout", "work")
	cfg, _ = Set(cfg, "theme", "night")
	if got, _ := Set(cfg, "preset", "pop"); got.Layout != "" {
		t.Errorf("layout %q kept after another preset", got.Layout)
	}
	if got, _ := Set(cfg, "colors.pivot", "7"); got.Theme != "" {
		t.Errorf("theme %q kept after a color changed", got.Theme)
	}
	if got, _ := Get(cfg, "layout"); got != "work" {
		t.Errorf("Get layout = %q", got)
	}
}

func TestEveryThemeRoleIsApplied(t *testing.T) {
	var roles strings.Builder
	for i, r := range defaultColors().Roles() {
		if i > 0 {
			roles.WriteString(", ")
		}
		roles.WriteString(`"` + r.Name + `": ` + strconv.Itoa(10+i))
	}
	cfg, err := Parse([]byte(`{"themes": {"all": {` + roles.String() + `}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = Set(cfg, "theme", "all")
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range cfg.Colors.Roles() {
		if r.Number != 10+i {
			t.Errorf("role %s is %d, the theme says %d", r.Name, r.Number, 10+i)
		}
	}
}

func TestSavedNamesAreSelectableAndOthersListThem(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		names := rapid.SliceOfNDistinct(rapid.StringMatching(`[a-z]{3,8}x`), 1, 5, rapid.ID[string]).Draw(t, "names")
		var layouts, themes []string
		for i, n := range names {
			layouts = append(layouts, `"`+n+`": {"preset": "bare", "panes": ["tree"]}`)
			themes = append(themes, `"`+n+`": {"pivot": `+strconv.Itoa(10+i)+`}`)
		}
		cfg, err := Parse([]byte(`{"layouts": {` + strings.Join(layouts, ",") + `}, "themes": {` + strings.Join(themes, ",") + `}}`))
		if err != nil {
			t.Fatal(err)
		}
		for i, n := range names {
			if c, err := cfg.UseLayout(n); err != nil || c.Layout != n {
				t.Fatalf("layout %q: %+v, %v", n, c, err)
			}
			if c, err := cfg.UseTheme(n); err != nil || c.Colors.Pivot != 10+i {
				t.Fatalf("theme %q: %+v, %v", n, c, err)
			}
		}
		_, lerr := cfg.UseLayout("unknown1")
		_, terr := cfg.UseTheme("unknown1")
		for _, n := range names {
			if !strings.Contains(lerr.Error(), n) || !strings.Contains(terr.Error(), n) {
				t.Fatalf("known name %q missing from %v / %v", n, lerr, terr)
			}
		}
	})
}

func TestSavingANameKeepsPresetNamesFree(t *testing.T) {
	text := "{}"
	_, err := saveText(t, &text, Snapshot{Config: Default()}, PartLayout, "quiet")
	if err == nil || !strings.Contains(err.Error(), `"quiet" is a preset`) {
		t.Errorf("error %v", err)
	}
	if _, err := saveText(t, &text, Snapshot{Config: Default()}, PartColors, "quiet"); err != nil {
		t.Errorf("a theme may be named like a preset: %v", err)
	}
}

func TestSavedSelectionsRoundTrip(t *testing.T) {
	text := savedFile
	cfg, _ := Parse([]byte(text))
	cfg, _ = Set(cfg, "layout", "work")
	cfg, _ = Set(cfg, "theme", "night")
	var err error
	if text, err = saveText(t, &text, Snapshot{Config: cfg}, PartLayout|PartColors, ""); err != nil {
		t.Fatal(err)
	}
	got, err := Parse([]byte(text))
	if err != nil || got.Layout != "work" || got.Theme != "night" || got.Colors.Pivot != 33 {
		t.Fatalf("reloaded %q %q: %v\n%s", got.Layout, got.Theme, err, text)
	}
	cfg.Layout, cfg.Theme = "", ""
	cfg.Preset = "pop"
	if text, err = saveText(t, &text, Snapshot{Config: cfg}, PartLayout|PartColors, ""); err != nil {
		t.Fatal(err)
	}
	got, _ = Parse([]byte(text))
	if got.Layout != "" || got.Preset != "pop" || got.Theme != "" {
		t.Errorf("layout %q preset %q theme %q after saving without names", got.Layout, got.Preset, got.Theme)
	}
}

func TestSavingAfterTheNameWasChosenByTheFileKeepsWhatWasChosen(t *testing.T) {
	tests := []struct {
		name, file string
		change     func(*Config)
		check      func(Config) string
	}{
		{"a color changed under a theme named in the file",
			`{"theme": "night", "themes": {"night": {"pivot": 33}}}`,
			func(c *Config) { *c, _ = Set(*c, "colors.guide", "200") },
			func(c Config) string {
				if c.Theme != "" || c.Colors.Pivot != 33 || c.Colors.Guide != 200 {
					return "theme " + c.Theme + " pivot " + strconv.Itoa(c.Colors.Pivot) + " guide " + strconv.Itoa(c.Colors.Guide)
				}
				return ""
			}},
		{"the screen changed under a layout named in the file beside another preset",
			`{"preset": "pop", "layout": "work", "layouts": {"work": {"preset": "guided"}}}`,
			func(c *Config) { c.Layout, c.Preset = "", "guided" },
			func(c Config) string {
				if c.Layout != "" || c.Preset != "guided" {
					return "layout " + c.Layout + " preset " + c.Preset
				}
				return ""
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := tt.file
			text, err := saveText(t, &text, from(t, tt.file, tt.change), PartLayout|PartColors, "")
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse([]byte(text))
			if err != nil {
				t.Fatal(err)
			}
			if msg := tt.check(got); msg != "" {
				t.Errorf("%s\n%s", msg, text)
			}
		})
	}
}
