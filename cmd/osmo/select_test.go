package main

import (
	tea "charm.land/bubbletea/v2"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

const namedFile = `{
  "layouts": {
    "outline": {"preset": "bare", "panes": ["tree"]},
    "calm":    {"preset": "dash", "panes": []},
    "figures": {"preset": "bare", "panes": ["stats"]}
  },
  "themes": {"night": {"pivot": 33, "word": 250}, "dusk": {"pivot": 208}}
}`

const (
	treeMark  = "Tree"
	statsMark = "word  1 / 10"
)

func settle(t *testing.T, c configured) string {
	t.Helper()
	if c.f.started == nil {
		t.Fatalf("the reader did not start: code %d, stderr %q", c.code, c.stderr)
	}
	m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	m = key(t, m, ch('x')) // an unbound key clears the message
	return viewOf(t, m)
}

func TestSavedLayoutAppliesLiveAndAtStart(t *testing.T) {
	tests := []struct {
		name       string
		tree, stat bool
	}{{"outline", true, false}, {"calm", false, false}, {"figures", false, true}}
	for _, tt := range tests {
		check := func(t *testing.T, view string) {
			t.Helper()
			if got := strings.Contains(view, treeMark); got != tt.tree {
				t.Errorf("tree shown %v, want %v:\n%s", got, tt.tree, view)
			}
			if got := strings.Contains(view, statsMark); got != tt.stat {
				t.Errorf("stats shown %v, want %v:\n%s", got, tt.stat, view)
			}
		}
		t.Run(tt.name+" live", func(t *testing.T) {
			_, m := startedReader(t, namedFile, nil)
			m, _ = command(t, m, "set layout="+tt.name)
			check(t, viewOf(t, m))
		})
		t.Run(tt.name+" by flag", func(t *testing.T) {
			check(t, settle(t, runConfigured(t, namedFile, nil, "--layout", tt.name, write(t, "a.md", timedText))))
		})
		t.Run(tt.name+" by file key", func(t *testing.T) {
			cfg := strings.Replace(namedFile, "{\n", "{\n\"layout\": \""+tt.name+"\",\n", 1)
			check(t, settle(t, runConfigured(t, cfg, nil, write(t, "a.md", timedText))))
		})
	}
}

func TestSaveALayoutByNameRestartAndSelectIt(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set layout=cockpit")
	m = key(t, m, ch('i')) // stats off
	m, _ = command(t, m, "w -l -n mine")
	if got := lastLine(m); !strings.Contains(got, "saved layout mine") {
		t.Fatalf("status %q", got)
	}
	m, _ = command(t, m, "set layout=mine")
	if got := lastLine(m); !strings.Contains(got, "layout=mine") {
		t.Errorf("a layout saved a moment ago cannot be chosen: %q", got)
	}
	m = key(t, m, ch('x'))
	want := viewOf(t, m)
	body, _ := os.ReadFile(c.file)

	if got := settle(t, runConfigured(t, string(body), nil, "--layout", "mine", write(t, "a.md", timedText))); got != want {
		t.Errorf("restarted with --layout mine:\n%s\nwant\n%s", got, want)
	}
	if got := settle(t, runConfigured(t, string(body), nil, write(t, "a.md", timedText))); got == want {
		t.Error("the layout was applied without being asked for")
	}
}

func TestSaveAThemeByNameRestartAndSelectIt(t *testing.T) {
	c, m := startedReader(t, `{"color": "always"}`, nil)
	m, _ = command(t, m, "set colors.pivot=33 colors.word=250")
	m, _ = command(t, m, "w -c -n night")
	body, _ := os.ReadFile(c.file)
	if !strings.Contains(string(body), `"night"`) {
		t.Fatalf("not saved:\n%s", body)
	}
	if strings.Contains(settle(t, runConfigured(t, string(body), nil, write(t, "a.md", timedText))), "38;5;33") {
		// the plain :w -c -n leaves the file's own colors alone
		t.Fatal("the theme was applied without being asked for")
	}
	for name, args := range map[string][]string{"flag": {"--theme", "night"}} {
		view := settle(t, runConfigured(t, string(body), nil, append(args, write(t, "a.md", timedText))...))
		if !strings.Contains(view, "38;5;33") || !strings.Contains(view, "38;5;250") {
			t.Errorf("%s: pivot 33 and word 250 not drawn:\n%q", name, view)
		}
	}
	command(t, m, "set theme=night -w")
	body, _ = os.ReadFile(c.file)
	if view := settle(t, runConfigured(t, string(body), nil, write(t, "a.md", timedText))); !strings.Contains(view, "38;5;33") {
		t.Errorf("file key: pivot 33 not drawn:\n%q", view)
	}
}

func TestThemeAppliesLive(t *testing.T) {
	_, m := startedReader(t, `{"color": "always", "themes": {"night": {"pivot": 33, "word": 250}}}`, nil)
	m, _ = command(t, m, "set theme=night")
	if view := viewOf(t, m); !strings.Contains(view, "38;5;33") || !strings.Contains(view, "38;5;250") {
		t.Errorf("theme night not drawn:\n%q", view)
	}
	if got := lastLine(m); !strings.Contains(got, "theme=night") {
		t.Errorf("status %q", got)
	}
}

func TestEveryColorRoleOfAThemeReachesTheReader(t *testing.T) {
	var roles []string
	for i, r := range config.Default().Colors.Roles() {
		roles = append(roles, `"`+r.Name+`": `+string(rune('0'+(i+10)/10))+string(rune('0'+(i+10)%10)))
	}
	cfg, err := config.Parse([]byte(`{"theme": "all", "themes": {"all": {` + strings.Join(roles, ",") + `}}}`))
	if err != nil {
		t.Fatal(err)
	}
	theme := readerOptions(cfg).Theme
	v := reflect.ValueOf(theme)
	if v.NumField() != len(roles) {
		t.Fatalf("the reader has %d colors and the file %d roles", v.NumField(), len(roles))
	}
	for i := 0; i < v.NumField(); i++ {
		if got := v.Field(i).Int(); got < 10 || got >= int64(10+len(roles)) {
			t.Errorf("%s is %d: not from the theme", reflect.TypeOf(theme).Field(i).Name, got)
		}
	}
	// the same for :set, which goes through Applied
	s := &liveSettings{getenv: func(string) string { return "" }}
	cfg, _ = config.Set(config.Config{Named: cfg.Named}, "theme", "all")
	s.cfg = cfg
	if got := s.applied([]tui.Change{{Key: "theme", Value: "all"}}).Theme; got != theme {
		t.Errorf("Applied theme %+v, want %+v", got, theme)
	}
}

func TestUnknownNamesListTheKnownOnes(t *testing.T) {
	doc := write(t, "a.md", timedText)
	flags := []struct {
		name string
		args []string
		want string
	}{
		{"layout flag", []string{"--layout", "outlin"}, `--layout: "outlin" is not one of bare, quiet, guided, dash, cockpit, pop, or a saved layout (calm, figures, outline)`},
		{"theme flag", []string{"--theme", "nigth"}, `--theme: "nigth" is not a saved theme (dusk, night)`},
	}
	for _, tt := range flags {
		t.Run(tt.name, func(t *testing.T) {
			c := runConfigured(t, namedFile, nil, append(tt.args, doc)...)
			if c.code != 1 || c.f.started != nil || !strings.Contains(c.stderr, tt.want) {
				t.Errorf("code %d, started %v, stderr %q; want it to say %q", c.code, c.f.started != nil, c.stderr, tt.want)
			}
		})
	}
	t.Run("flag with no config file", func(t *testing.T) {
		c := runConfigured(t, namedFile, nil, "--no-config", "--theme", "night", doc)
		if c.code != 1 || !strings.Contains(c.stderr, "none saved") || !strings.Contains(c.stderr, "--no-config") {
			t.Errorf("code %d, stderr %q", c.code, c.stderr)
		}
	})
	t.Run("file key", func(t *testing.T) {
		c := runConfigured(t, "{\n  \"theme\": \"nigth\",\n  \"themes\": {\"night\": {}}\n}", nil, doc)
		if c.code != 1 || !strings.Contains(c.stderr, `config.json:2: theme: "nigth" is not a saved theme (night)`) {
			t.Errorf("code %d, stderr %q", c.code, c.stderr)
		}
	})
	for _, tt := range []struct{ line, want string }{
		{"set layout=outlin", `layout: "outlin" is not one of bare, quiet, guided`}, // the row is cut at the width; the flag shows the names
		{"set theme=nigth", `"nigth" is not a saved theme (dusk, night)`},
	} {
		t.Run(tt.line, func(t *testing.T) {
			_, m := startedReader(t, namedFile, nil)
			screen := func(m tea.Model) string {
				rows := strings.Split(viewOf(t, m), "\n")
				return strings.Join(rows[:len(rows)-2], "\n") // without the message row
			}
			before := screen(m)
			m, _ = command(t, m, tt.line)
			if got := lastLine(m); !strings.Contains(got, tt.want) {
				t.Errorf("status %q, want it to say %q", got, tt.want)
			}
			if after := screen(m); after != before {
				t.Errorf("a refused name changed the screen:\n%s\n%s", before, after)
			}
		})
	}
}

func TestPlainWriteAfterChangingAChosenLayoutDropsTheName(t *testing.T) {
	c, m := startedReader(t, namedFile, nil)
	m, _ = command(t, m, "set layout=outline -w")
	if cfg := loadFile(t, c.file); cfg.Layout != "outline" {
		t.Fatalf("layout %q after :set layout=outline -w", cfg.Layout)
	}
	m = key(t, m, ch('i')) // stats on: no longer the saved layout
	m, _ = command(t, m, "w -l")
	if cfg := loadFile(t, c.file); cfg.Layout != "" || cfg.Preset != "bare" {
		t.Errorf("layout %q preset %q: the saved name would override the screen at the next start", cfg.Layout, cfg.Preset)
	}
}

func TestSetLayoutWithAPresetStillWorksAndDiscardGoesBack(t *testing.T) {
	_, m := startedReader(t, namedFile, nil)
	m, _ = command(t, m, "set layout=outline")
	m, _ = command(t, m, "set layout=dash")
	if v := viewOf(t, m); strings.Contains(v, treeMark) || !strings.Contains(v, statsMark) {
		t.Errorf("layout=dash did not give the dash panes:\n%s", v)
	}
	m, _ = command(t, m, "set layout=outline")
	m, _ = command(t, m, "e!")
	if v := viewOf(t, m); strings.Contains(v, treeMark) {
		t.Errorf("e! kept the tree of the saved layout:\n%s", v)
	}
}

func TestWritingANamedLayoutWithAPresetNameIsRefused(t *testing.T) {
	c, m := startedReader(t, namedFile, nil)
	before, _ := os.ReadFile(c.file)
	m, _ = command(t, m, "w -l -n quiet")
	if got := lastLine(m); !strings.Contains(got, `"quiet" is a preset`) {
		t.Errorf("status %q", got)
	}
	if after, _ := os.ReadFile(c.file); string(after) != string(before) {
		t.Error("the file changed")
	}
}

func TestSavingAColorUnderAThemeChosenInTheFileWorks(t *testing.T) {
	c, m := startedReader(t, `{"theme": "night", "themes": {"night": {"pivot": 33}}}`, nil)
	m, _ = command(t, m, "set colors.guide=200")
	m, _ = command(t, m, "w -c")
	if got := lastLine(m); !strings.Contains(got, "saved colors") {
		t.Fatalf("status %q", got)
	}
	if cfg := loadFile(t, c.file); cfg.Theme != "" || cfg.Colors.Pivot != 33 || cfg.Colors.Guide != 200 {
		t.Errorf("theme %q colors %+v", cfg.Theme, cfg.Colors)
	}
}

func TestSavedLayoutArrangementIsRestored(t *testing.T) {
	const arranged = `{"layouts": {
	  "plain": {"preset": "bare", "panes": ["tree", "stats"]},
	  "rows":  {"preset": "bare", "panes": ["tree", "stats"], "arrange": {"rows": [["reader"], ["tree", "stats"], ["keys"]]}}}}`
	_, m := startedReader(t, arranged, nil)
	m, _ = command(t, m, "set layout=plain")
	plain := viewOf(t, m)
	m, _ = command(t, m, "set layout=rows")
	if got := viewOf(t, m); got == plain {
		t.Errorf("the arrangement was not applied live:\n%s", got)
	}
	live := viewOf(t, m)
	cfg := strings.Replace(arranged, "{\"layouts\"", "{\"layout\": \"rows\", \"layouts\"", 1)
	if got := settle(t, runConfigured(t, cfg, nil, write(t, "a.md", timedText))); !sameScreen(got, live) {
		t.Errorf("at start:\n%s\nwant\n%s", got, live)
	}
	m, _ = command(t, m, "set layout=bare")
	m, _ = command(t, m, "set layout=plain")
	if got := viewOf(t, m); got != plain {
		t.Errorf("a preset chosen after the arranged layout kept its arrangement:\n%s\nwant\n%s", got, plain)
	}
}

// sameScreen compares two views without their message row.
func sameScreen(a, b string) bool {
	cut := func(s string) string { rows := strings.Split(s, "\n"); return strings.Join(rows[:len(rows)-2], "\n") }
	return cut(a) == cut(b)
}
