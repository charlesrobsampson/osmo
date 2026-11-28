package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
)

const savedFile = `// my osmo
{
  // reading speed
  "wpm": 200, // slow
  "mode": "pivot",
  "colors": { "pivot": 9 },
  "keys": { "bind": { "play_pause": ["p"] } }
}
`

func key(t *testing.T, m tea.Model, k tea.KeyPressMsg) tea.Model {
	t.Helper()
	m, _ = m.Update(k)
	return m
}

func ch(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

func loadFile(t *testing.T, path string) config.Config {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("the saved file does not load: %v", err)
	}
	return cfg
}

// panes is the screen without the status rows, which hold the last message
// and the document's name, so two sessions with the same panes look alike.
func panes(m tea.Model) string {
	rows := strings.Split(m.View().Content, "\n")
	return strings.NewReplacer("a.md", "doc", "b.md", "doc").Replace(strings.Join(rows[:len(rows)-3], "\n"))
}

func TestWriteSavesWhatSetChanged(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set wpm=400")
	m, _ = command(t, m, "w")
	if got := lastLine(m); !strings.Contains(got, "saved") {
		t.Errorf("status %q", got)
	}
	text, _ := os.ReadFile(c.file)
	for _, want := range []string{"// my osmo", "// reading speed", `"wpm": 400, // slow`, `"mode": "pivot"`} {
		if !strings.Contains(string(text), want) {
			t.Errorf("file lacks %q:\n%s", want, text)
		}
	}
	if cfg := loadFile(t, c.file); cfg.WPM != 400 || cfg.Colors.Pivot != 9 {
		t.Errorf("loads as wpm %d pivot %d", cfg.WPM, cfg.Colors.Pivot)
	}
}

func TestEachFlagWritesOnlyItsPart(t *testing.T) {
	changes := []string{"set wpm=400 mode=page", "set colors.pivot=33", "set layout=dash", "map quit x"}
	tests := []struct {
		flags string
		check func(*testing.T, config.Config)
	}{
		{"-s", func(t *testing.T, c config.Config) {
			if c.WPM != 400 || c.Mode != "page" || c.Colors.Pivot != 9 || c.Preset != "quiet" || hasQuitBound(c) {
				t.Errorf("settings only: %+v keys %+v", c, c.Keys)
			}
		}},
		{"-c", func(t *testing.T, c config.Config) {
			if c.Colors.Pivot != 33 || c.WPM != 200 || c.Mode != "pivot" || c.Preset != "quiet" || hasQuitBound(c) {
				t.Errorf("colors only: %+v keys %+v", c, c.Keys)
			}
		}},
		{"-l", func(t *testing.T, c config.Config) {
			if c.Preset != "dash" || c.WPM != 200 || c.Colors.Pivot != 9 || hasQuitBound(c) {
				t.Errorf("layout only: %+v keys %+v", c, c.Keys)
			}
		}},
		{"-k", func(t *testing.T, c config.Config) {
			if !hasQuitBound(c) || c.WPM != 200 || c.Colors.Pivot != 9 || c.Preset != "quiet" {
				t.Errorf("keys only: %+v keys %+v", c, c.Keys)
			}
			if _, err := keys.FromConfig(c.KeyBindings()); err != nil {
				t.Errorf("the saved keys clash: %v", err)
			}
		}},
		{"-l -c", func(t *testing.T, c config.Config) {
			if c.Preset != "dash" || c.Colors.Pivot != 33 || c.WPM != 200 || hasQuitBound(c) {
				t.Errorf("layout and colors: %+v", c)
			}
		}},
		{"--all", func(t *testing.T, c config.Config) {
			if c.Preset != "dash" || c.Colors.Pivot != 33 || c.WPM != 400 || c.Mode != "page" || !hasQuitBound(c) {
				t.Errorf("everything: %+v keys %+v", c, c.Keys)
			}
		}},
		{"", func(t *testing.T, c config.Config) {
			if c.Preset != "dash" || c.Colors.Pivot != 33 || c.WPM != 400 || !hasQuitBound(c) {
				t.Errorf("plain :w saves everything: %+v keys %+v", c, c.Keys)
			}
		}},
	}
	for _, tt := range tests {
		t.Run("w "+tt.flags, func(t *testing.T) {
			c, m := startedReader(t, savedFile, nil)
			for _, line := range changes {
				m, _ = command(t, m, line)
			}
			m, _ = command(t, m, strings.TrimSpace("w "+tt.flags))
			if got := lastLine(m); !strings.Contains(got, "saved") {
				t.Fatalf("status %q", got)
			}
			tt.check(t, loadFile(t, c.file))
			text, _ := os.ReadFile(c.file)
			if !strings.Contains(string(text), "// my osmo") || !strings.Contains(string(text), "// slow") {
				t.Errorf("comments lost:\n%s", text)
			}
		})
	}
}

func hasQuitBound(c config.Config) bool {
	_, bind := c.KeyBindings()
	_, ok := bind["quit"]
	return ok
}

func TestANewSessionStartsWhereTheLastWasSaved(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set wpm=400 layout=cockpit mode=scroll colors.title=77")
	m, _ = command(t, m, "map quit x")
	command(t, m, "w")

	next := runConfigured2(t, c.file, write(t, "b.md", timedText))
	cfg := loadFile(t, c.file)
	if cfg.WPM != 400 || cfg.Preset != "cockpit" || cfg.Mode != "scroll" || cfg.Colors.Title != 77 {
		t.Errorf("restart reads %+v", cfg)
	}
	m2, _ := next.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	if next, cmd := m2.Update(ch('x')); !quitsAfter(next, cmd) {
		t.Error("x does not quit in the next session though the keys were saved")
	}
}

// runConfigured2 starts the reader again on the config file already there.
func runConfigured2(t *testing.T, file, doc string) configured {
	t.Helper()
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return runConfigured(t, string(body), nil, doc)
}

func TestWriteCreatesTheFileWhenThereIsNone(t *testing.T) {
	c, m := startedReader(t, "", nil)
	if _, err := os.Stat(c.file); err == nil {
		t.Fatal("the file is there already")
	}
	m, _ = command(t, m, "set wpm=450 -w")
	if got := lastLine(m); !strings.Contains(got, "saved settings") {
		t.Errorf("status %q", got)
	}
	text, _ := os.ReadFile(c.file)
	if !strings.Contains(string(text), "// osmo configuration.") {
		t.Errorf("not the template:\n%s", text)
	}
	if cfg := loadFile(t, c.file); cfg.WPM != 450 {
		t.Errorf("wpm %d", cfg.WPM)
	}
}

func TestWriteSavesWhatTheKeysChose(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m = key(t, m, ch('r'))                           // ticker
	m = key(t, m, tea.KeyPressMsg{Code: tea.KeyTab}) // guided
	command(t, m, "w -s -l")
	if cfg := loadFile(t, c.file); cfg.Mode != "ticker" || cfg.Preset != "guided" {
		t.Errorf("mode %s preset %s", cfg.Mode, cfg.Preset)
	}
}

func TestWriteNamesALayoutAndATheme(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set layout=cockpit colors.pivot=33")
	m = key(t, m, ch('i')) // stats off
	m, _ = command(t, m, "w -l -n work")
	m, _ = command(t, m, "w -c -n night")
	cfg := loadFile(t, c.file)
	if l := cfg.Named.Layouts["work"]; l.Preset != "cockpit" || strings.Join(l.Panes, ",") != "tree,keys" {
		t.Errorf("layout %+v", l)
	}
	if th := cfg.Named.Themes["night"]; th.Pivot != 33 {
		t.Errorf("theme %+v", th)
	}
	if cfg.Preset != "quiet" || cfg.Colors.Pivot != 9 {
		t.Errorf("a name changed the file's own settings: preset %s pivot %d", cfg.Preset, cfg.Colors.Pivot)
	}
	text, _ := os.ReadFile(c.file)
	if !strings.Contains(string(text), "// my osmo") {
		t.Errorf("comments lost:\n%s", text)
	}
	if next, cmd := command(t, m, "q"); quitsAfter(next, cmd) {
		t.Error("named saves counted as saving the layout and colors in use")
	}
}

func TestWriteErrorsLeaveTheFileAlone(t *testing.T) {
	tests := []struct {
		name string
		file string // the file when :w runs
		line string
		say  string
	}{
		{"-n without a part", savedFile, "w -n x", "exactly one of -l or -c"},
		{"-n with keys", savedFile, "w -k -n x", "exactly one of -l or -c"},
		{"a bad name", savedFile, "w -l -n a/b", "a name is letters"},
		{"a file with a problem", "{\n\"wpm\": \"fast\"\n}\n", "w", "not saved, the file has a problem"},
		{"a file with a problem, part", "{\n\"wpm\": \"fast\"\n}\n", "w -c", ":2: wpm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, m := startedReader(t, savedFile, nil)
			if err := os.WriteFile(c.file, []byte(tt.file), 0o644); err != nil {
				t.Fatal(err)
			}
			m, _ = command(t, m, "set wpm=400")
			m, _ = command(t, m, tt.line)
			if got := lastLine(m); !strings.Contains(got, tt.say) {
				t.Errorf("status %q does not say %q", got, tt.say)
			}
			after, _ := os.ReadFile(c.file)
			if string(after) != tt.file {
				t.Errorf("file changed:\n%s", after)
			}
			if entries, _ := os.ReadDir(filepath.Dir(c.file)); len(entries) != 1 {
				t.Errorf("%d files in the config directory, want only the config", len(entries))
			}
			if next, cmd := command(t, m, "q"); quitsAfter(next, cmd) {
				t.Error("quit though nothing was saved")
			}
		})
	}
}

func TestQuitFlowAroundSaving(t *testing.T) {
	_, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set wpm=400")
	m, cmd := command(t, m, "q")
	if quitsAfter(m, cmd) || !strings.Contains(lastLine(m), "unsaved settings") {
		t.Fatalf("quit with unsaved changes; status %q", lastLine(m))
	}
	m, _ = command(t, m, "w")
	if next, cmd := command(t, m, "q"); !quitsAfter(next, cmd) {
		t.Error("did not quit after saving")
	}
}

func TestDiscardGoesBackToTheStartAndTheLastSave(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set wpm=400 colors.pivot=33")
	m, _ = command(t, m, "w -c")
	m, _ = command(t, m, "set wpm=500 colors.pivot=44 mode=page")
	m, _ = command(t, m, "e!")
	if got := lastLine(m); !strings.Contains(got, "dropped") {
		t.Errorf("status %q", got)
	}
	for line, want := range map[string]string{"set wpm?": "wpm=200", "set colors.pivot?": "colors.pivot=33", "set mode?": "mode=pivot"} {
		if m, _ = command(t, m, line); !strings.Contains(lastLine(m), want) {
			t.Errorf(":%s says %q, want %s", line, lastLine(m), want)
		}
	}
	if cfg := loadFile(t, c.file); cfg.WPM != 200 || cfg.Colors.Pivot != 33 {
		t.Errorf("file wpm %d pivot %d", cfg.WPM, cfg.Colors.Pivot)
	}
	if next, cmd := command(t, m, "q"); !quitsAfter(next, cmd) {
		t.Error("warns after :e!")
	}
}

func TestWriteWithoutAPlaceForTheFile(t *testing.T) {
	var out, errb bytes.Buffer
	f := newFakeEnv(map[string]string{"TERM": "xterm"}, true)
	f.env.home = nil
	if code := runWith([]string{write(t, "a.md", timedText)}, &out, &errb, f.env); code != 0 || f.started == nil {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	m, _ := f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	m, _ = command(t, m, "set wpm=400")
	m, _ = command(t, m, "w")
	if got := lastLine(m); !strings.Contains(got, "no home directory") {
		t.Errorf("status %q", got)
	}
}

func TestWriteWithNoConfigNeverTouchesTheFile(t *testing.T) {
	c := runConfigured(t, savedFile, nil, "--no-config", write(t, "a.md", timedText))
	if c.f.started == nil {
		t.Fatalf("code %d, stderr %q", c.code, c.stderr)
	}
	m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	m, _ = command(t, m, "set wpm=400")
	m, _ = command(t, m, "w")
	if got := lastLine(m); !strings.Contains(got, "--no-config") {
		t.Errorf("status %q", got)
	}
	if after, _ := os.ReadFile(c.file); string(after) != savedFile {
		t.Errorf("the file changed:\n%s", after)
	}
	if next, cmd := command(t, m, "q"); !quitsAfter(next, cmd) {
		t.Error("warned about changes that cannot be saved on this run")
	}
}

func TestWriteSavesMovedPanesAndTheNextSessionStartsWithThem(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set layout=cockpit")
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	unmoved := panes(m)
	for _, line := range []string{"move tree right", "resize tree width +4", "move keys up"} {
		m, _ = command(t, m, line)
	}
	moved := panes(m)
	m, _ = command(t, m, "w -l")
	if got := lastLine(m); !strings.Contains(got, "saved layout") {
		t.Fatalf("status %q", got)
	}
	cfg := loadFile(t, c.file)
	want := &config.Arrangement{Row: []string{"stats", "reader", "tree"}, KeysTop: true, Grow: map[string]int{"tree": 4}}
	if !reflect.DeepEqual(cfg.Arrange, want) {
		t.Errorf("file holds %+v, want %+v", cfg.Arrange, want)
	}
	text, _ := os.ReadFile(c.file)
	if !strings.Contains(string(text), "// my osmo") || !strings.Contains(string(text), "// slow") {
		t.Errorf("comments lost:\n%s", text)
	}

	next := runConfigured2(t, c.file, write(t, "b.md", timedText))
	m2, _ := next.f.started.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := arrangementOf(loadFile(t, next.file).Arrange)
	if !reflect.DeepEqual(got.Rows, [][]layout.Slot{{layout.SlotKeys}, {layout.SlotStats, layout.SlotReader, layout.SlotTree}}) || got.Size(layout.SlotTree, 10) != 14 {
		t.Errorf("the next session starts with %+v", got)
	}
	if shown := panes(m2); shown != moved || shown == unmoved {
		t.Errorf("the next session shows other panes.\nmoved:\n%s\nnext:\n%s", moved, shown)
	}
}

func TestWriteSavesMovedPanesUnderAName(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set layout=cockpit")
	m, _ = command(t, m, "move reader left")
	m, _ = command(t, m, "w -l -n work")
	cfg := loadFile(t, c.file)
	l := cfg.Named.Layouts["work"]
	if l.Arrange == nil || strings.Join(l.Arrange.Row, ",") != "reader,tree,stats" {
		t.Errorf("named layout holds %+v", l.Arrange)
	}
	if cfg.Arrange != nil {
		t.Errorf("a named save changed the file's own arrangement: %+v", cfg.Arrange)
	}
}

func TestRevertGoesBackToTheSavedPanes(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = command(t, m, "set layout=cockpit")
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m, _ = command(t, m, "move tree right")
	m, _ = command(t, m, "w -l")
	saved := panes(m)
	m, _ = command(t, m, "move keys up")
	if panes(m) == saved {
		t.Fatal("moving the keys changed nothing")
	}
	m, _ = command(t, m, "e!")
	if got := panes(m); got != saved {
		t.Errorf("after :e! the panes are not the saved ones.\nsaved:\n%s\nnow:\n%s", saved, got)
	}
	if got := arrangementOf(loadFile(t, c.file).Arrange); !reflect.DeepEqual(got.Rows, [][]layout.Slot{{layout.SlotStats, layout.SlotReader, layout.SlotTree}, {layout.SlotKeys}}) {
		t.Errorf("the saved panes are %+v", got)
	}
}

func TestWriteSavesStackedPanesAndTheNextSessionStartsWithThem(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = command(t, m, "set layout=cockpit")
	for _, line := range []string{"move tree row top", "resize tree +3", "move stats left"} {
		m, _ = command(t, m, line)
	}
	moved := panes(m)
	m, _ = command(t, m, "w -l")
	if got := lastLine(m); !strings.Contains(got, "saved layout") {
		t.Fatalf("status %q", got)
	}
	text, _ := os.ReadFile(c.file)
	for _, want := range []string{`"rows": [["tree"], ["stats", "reader"], ["keys"]]`, `"tall": {"tree": `} {
		if !strings.Contains(string(text), want) {
			t.Errorf("file lacks %s:\n%s", want, text)
		}
	}

	next := runConfigured2(t, c.file, write(t, "b.md", timedText))
	m2, _ := next.f.started.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	got := arrangementOf(loadFile(t, next.file).Arrange)
	wantRows := [][]layout.Slot{{layout.SlotTree}, {layout.SlotStats, layout.SlotReader}, {layout.SlotKeys}}
	if !reflect.DeepEqual(got.Rows, wantRows) || got.Tall[layout.SlotTree] == 0 {
		t.Errorf("the next session starts with %+v", got)
	}
	if shown := panes(m2); shown != moved {
		t.Errorf("the next session shows other panes.\nmoved:\n%s\nnext:\n%s", moved, shown)
	}
}

func TestFilesWithTheOldArrangementStillStartAsTheyWere(t *testing.T) {
	old := `{"preset": "cockpit", "arrange": {"row": ["stats", "reader", "tree"], "keys_top": true, "grow": {"keys": 1, "tree": 4}}}`
	c := runConfigured(t, old, nil, write(t, "a.md", timedText))
	if c.f.started == nil {
		t.Fatalf("code %d, stderr %q", c.code, c.stderr)
	}
	got := arrangementOf(loadFile(t, c.file).Arrange)
	wantRows := [][]layout.Slot{{layout.SlotKeys}, {layout.SlotStats, layout.SlotReader, layout.SlotTree}}
	if !reflect.DeepEqual(got.Rows, wantRows) || got.Tall[layout.SlotKeys] != 1 || got.Grow[layout.SlotTree] != 4 || got.Grow[layout.SlotKeys] != 0 {
		t.Errorf("an old file starts with %+v", got)
	}
}

func TestWriteSavesTheHeightOfASharedRowAndTheNextSessionStartsWithIt(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = command(t, m, "set layout=cockpit")
	m, _ = command(t, m, "resize tree -5")
	resized := panes(m)
	m, _ = command(t, m, "w -l")
	text, _ := os.ReadFile(c.file)
	was := arrangementOf(loadFile(t, c.file).Arrange).Height[layout.SlotTree]
	if want := fmt.Sprintf(`"height": {"tree": %d}`, was); was == 0 || !strings.Contains(string(text), want) {
		t.Fatalf("file lacks %s:\n%s", want, text)
	}

	next := runConfigured2(t, c.file, write(t, "b.md", timedText))
	m2, _ := next.f.started.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if got := arrangementOf(loadFile(t, next.file).Arrange).Height[layout.SlotTree]; got != was {
		t.Errorf("the next session starts with a row %d tall, want %d", got, was)
	}
	if got := panes(m2); got != resized {
		t.Errorf("the next session shows another row height.\nresized:\n%s\nnext:\n%s", resized, got)
	}
}

func TestOldFilesWithATallPaneInASharedRowStartAsTheyWere(t *testing.T) {
	old := `{"preset": "cockpit", "arrange": {"rows": [["tree", "reader", "stats"], ["keys"]], "tall": {"tree": 4}}}`
	c := runConfigured(t, old, nil, write(t, "a.md", timedText))
	m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	got := arrangementOf(loadFile(t, c.file).Arrange)
	if len(got.Height) != 0 || got.Tall[layout.SlotTree] != 4 {
		t.Errorf("an old file starts with %+v", got)
	}
	fresh := runConfigured(t, `{"preset": "cockpit"}`, nil, write(t, "a.md", timedText))
	m2, _ := fresh.f.started.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.View().Content != m2.View().Content {
		t.Error("a tall entry for a pane in a shared row changed the screen")
	}
}

func TestWriteSavesTheWidthsOfAReaderlessRowAndTheNextSessionStartsWithThem(t *testing.T) {
	c, m := startedReader(t, savedFile, nil)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = command(t, m, "set layout=cockpit")
	for _, line := range []string{"move reader row bottom", "resize stats width +5", "resize tree width +2"} {
		m, _ = command(t, m, line)
	}
	want := panes(m)
	m, _ = command(t, m, "w -l")
	if got := lastLine(m); !strings.Contains(got, "saved layout") {
		t.Fatalf("status %q", got)
	}
	text, _ := os.ReadFile(c.file)
	if !strings.Contains(string(text), `"grow"`) {
		t.Errorf("file holds no widths:\n%s", text)
	}

	next := runConfigured2(t, c.file, write(t, "b.md", timedText))
	m2, _ := next.f.started.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if got := arrangementOf(loadFile(t, next.file).Arrange); len(got.Grow) == 0 {
		t.Errorf("the next session starts without the widths: %+v", got)
	}
	if got := panes(m2); got != want {
		t.Errorf("the next session starts with other panes.\nwant:\n%s\ngot:\n%s", want, got)
	}
}
