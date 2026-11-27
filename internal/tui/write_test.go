package tui

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// fileSettings is fakeSettings that also keeps a config file in memory: what
// is saved is what Revert returns to.
type fileSettings struct {
	*fakeSettings
	saved map[string]string
	saves []SaveRequest
	fail  error

	noTarget error // why there is no file to save to
}

func newFileSettings() *fileSettings {
	fs := newFakeSettings()
	return &fileSettings{fakeSettings: fs, saved: maps.Clone(fs.vals)}
}

func (f *fileSettings) Target() (string, error) { return "config.json", f.noTarget }

func (f *fileSettings) Save(req SaveRequest) (SaveResult, error) {
	if f.fail != nil {
		return SaveResult{}, f.fail
	}
	f.saves = append(f.saves, req)
	if req.Name != "" {
		return SaveResult{Path: "config.json", Wrote: true}, nil
	}
	for k, v := range f.vals {
		switch {
		case k == "layout" && req.Parts.Layout, strings.HasPrefix(k, "colors.") && req.Parts.Colors,
			k != "layout" && !strings.HasPrefix(k, "colors.") && req.Parts.Settings:
			f.saved[k] = v
		}
	}
	return SaveResult{Path: "config.json", Wrote: true}, nil
}

func (f *fileSettings) Revert() ([]Change, Applied, error) {
	var changes []Change
	for _, k := range slices.Sorted(maps.Keys(f.saved)) {
		if f.vals[k] != f.saved[k] {
			changes = append(changes, Change{k, f.saved[k]})
		}
	}
	f.vals = maps.Clone(f.saved)
	applied, err := f.fakeSettings.Set(nil)
	return changes, applied, err
}

func writeModel(t *testing.T) (Model, *fileSettings) {
	t.Helper()
	fs := newFileSettings()
	return titled(t, 60, 10, Options{Settings: fs}), fs
}

func TestWriteFlags(t *testing.T) {
	all := SaveParts{true, true, true, true}
	tests := []struct {
		line  string
		parts SaveParts
		name  string
		say   string
	}{
		{"w", all, "", "saved layout, colors, keys, settings to config.json"},
		{"w --all", all, "", "saved layout, colors, keys, settings to config.json"},
		{"w -l", SaveParts{Layout: true}, "", "saved layout to config.json"},
		{"w -c", SaveParts{Colors: true}, "", "saved colors to config.json"},
		{"w -k", SaveParts{Keys: true}, "", "saved keys to config.json"},
		{"w -s", SaveParts{Settings: true}, "", "saved settings to config.json"},
		{"w -l -c", SaveParts{Layout: true, Colors: true}, "", "saved layout, colors to config.json"},
		{"w -k -s -l", SaveParts{Layout: true, Keys: true, Settings: true}, "", "saved layout, keys, settings to config.json"},
		{"w -l -n work", SaveParts{Layout: true}, "work", "saved layout work to config.json"},
		{"w -n night -c", SaveParts{Colors: true}, "night", "saved colors night to config.json"},
		{":w", all, "", "saved"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m, fs := writeModel(t)
			m, _ = command(t, m, tt.line)
			if len(fs.saves) != 1 {
				t.Fatalf("%d saves, want 1; status %q", len(fs.saves), message(m))
			}
			if got := fs.saves[0]; got.Parts != tt.parts || got.Name != tt.name {
				t.Errorf("saved %+v name %q, want %+v name %q", got.Parts, got.Name, tt.parts, tt.name)
			}
			if got := message(m); !strings.Contains(got, tt.say) {
				t.Errorf("status %q does not say %q", got, tt.say)
			}
		})
	}
}

func TestWriteErrors(t *testing.T) {
	tests := []struct{ line, say string }{
		{"w -n work", "exactly one of -l or -c"},
		{"w -k -n work", "exactly one of -l or -c"},
		{"w -s -n work", "exactly one of -l or -c"},
		{"w -l -c -n work", "exactly one of -l or -c"},
		{"w -l -k -n work", "exactly one of -l or -c"},
		{"w --all -n work", "cannot be combined"},
		{"w --all -l", "cannot be combined"},
		{"w -n", "wants a name"},
		{"w -x", `unknown flag "-x"`},
		{"w work", `unknown flag "work"`},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m, fs := writeModel(t)
			m, _ = command(t, m, tt.line)
			if got := message(m); !strings.Contains(got, tt.say) {
				t.Errorf("status %q does not say %q", got, tt.say)
			}
			if len(fs.saves) != 0 {
				t.Errorf("saved %+v after an error", fs.saves)
			}
		})
	}
}

func TestWriteSendsWhatTheReaderHolds(t *testing.T) {
	m, fs := writeModel(t)
	m, _ = send(t, m, press('r')) // next mode: ticker
	m, _ = send(t, m, tabKey)     // next layout: guided, which shows the keys pane
	m, _ = send(t, m, press('i')) // the stats pane too
	m, _ = command(t, m, "w -l -n work")
	got := fs.saves[0]
	if got.Mode != "ticker" || got.Preset != "guided" || !slices.Equal(got.Panes, []string{"stats", "keys"}) {
		t.Errorf("sent mode %s preset %s panes %v", got.Mode, got.Preset, got.Panes)
	}
	if len(got.Keymap) == 0 {
		t.Error("no keymap sent")
	}
}

func TestWritePanesOfEachLayout(t *testing.T) {
	tests := []struct {
		name  string
		setup []string
		keys  []tea.KeyPressMsg
		panes []string
	}{
		{"bare shows none", []string{"set layout=bare"}, nil, []string{}},
		{"dash starts on the stats tab", []string{"set layout=dash"}, nil, []string{"stats"}},
		{"dash on the keys tab", []string{"set layout=dash"}, []tea.KeyPressMsg{press('T')}, []string{"keys"}},
		{"dash with the slot closed", []string{"set layout=dash"}, []tea.KeyPressMsg{press('i')}, []string{}},
		{"cockpit shows all three in order", []string{"set layout=cockpit"}, nil, []string{"tree", "stats", "keys"}},
		{"cockpit without stats", []string{"set layout=cockpit"}, []tea.KeyPressMsg{press('i')}, []string{"tree", "keys"}},
		{"quiet with the tree opened", nil, []tea.KeyPressMsg{press('t')}, []string{"tree"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, fs := writeModel(t)
			for _, line := range tt.setup {
				m, _ = command(t, m, line)
			}
			for _, k := range tt.keys {
				m, _ = send(t, m, k)
			}
			m, _ = command(t, m, "w -l -n x")
			if got := fs.saves[len(fs.saves)-1].Panes; !slices.Equal(got, tt.panes) {
				t.Errorf("panes %v, want %v", got, tt.panes)
			}
		})
	}
}

func TestWriteWithNothingToSayItIsAMessage(t *testing.T) {
	m, fs := writeModel(t)
	fs.fail = errors.New("not saved: wpm: 0 is out of range")
	m, _ = command(t, m, "w")
	if got := message(m); !strings.Contains(got, "not saved: wpm: 0 is out of range") {
		t.Errorf("status %q", got)
	}
	m, cmd := send(t, m, press(' '))
	if cmd == nil && !m.Playing() {
		t.Error("the reader stopped working after a failed save")
	}
}

func TestWriteWithoutAConfigFile(t *testing.T) {
	tests := []struct {
		name string
		opts func() Options
		say  string
	}{
		{"no settings", func() Options { return Options{} }, "not available"},
		{"settings that cannot save", func() Options { return Options{Settings: newFakeSettings()} }, "no config file to save to"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := titled(t, 60, 10, tt.opts())
			for _, line := range []string{"w", "e!"} {
				m, _ = command(t, m, line)
				if got := message(m); !strings.Contains(got, tt.say) {
					t.Errorf(":%s says %q, want %q", line, got, tt.say)
				}
			}
		})
	}
}

func quits(t *testing.T, cmd tea.Cmd) bool {
	t.Helper()
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuitWithUnsavedChangesWarns(t *testing.T) {
	tests := []struct {
		name  string
		setup []string
		quit  func(*testing.T, Model) (Model, tea.Cmd)
		warns string
	}{
		{"set then :q", []string{"set wpm=400"}, func(t *testing.T, m Model) (Model, tea.Cmd) { return command(t, m, "q") }, "settings"},
		{"set then the quit key", []string{"set wpm=400"}, func(t *testing.T, m Model) (Model, tea.Cmd) { return send(t, m, press('q')) }, "settings"},
		{"colors", []string{"set colors.pivot=33"}, func(t *testing.T, m Model) (Model, tea.Cmd) { return command(t, m, "q") }, "colors"},
		{"layout", []string{"set layout=dash"}, func(t *testing.T, m Model) (Model, tea.Cmd) { return command(t, m, "q") }, "layout"},
		{"map", []string{"map quit x"}, func(t *testing.T, m Model) (Model, tea.Cmd) { return send(t, m, press('x')) }, "keys"},
		{"several", []string{"set wpm=400", "set colors.pivot=2", "map quit x"}, func(t *testing.T, m Model) (Model, tea.Cmd) { return command(t, m, "q") }, "colors, keys, settings"},
		{"ctrl+c at the prompt", []string{"set wpm=400"}, func(t *testing.T, m Model) (Model, tea.Cmd) {
			return send(t, typeLine(t, m, "se"), tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		}, "settings"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := writeModel(t)
			for _, line := range tt.setup {
				m, _ = command(t, m, line)
			}
			m, cmd := tt.quit(t, m)
			if quits(t, cmd) {
				t.Fatal("quit with unsaved changes")
			}
			if got := message(m); !strings.HasPrefix(got, "unsaved ") || !strings.Contains(got, tt.warns) || !strings.Contains(got, ":q!") {
				t.Errorf("status %q", got)
			}
		})
	}
}

func TestQuitAfterSavingOrDroppingOrForcing(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
	}{
		{"nothing changed", nil},
		{"saved all", []string{"set wpm=400", "w"}},
		{"saved with -w", []string{"set wpm=400 -w"}},
		{"saved the part", []string{"set colors.pivot=2", "w -c"}},
		{"dropped", []string{"set wpm=400", "e!"}},
		{"keys saved", []string{"map quit x", "w -k"}},
		{"a layout picked with a key is not an unsaved change", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := writeModel(t)
			for _, line := range tt.lines {
				m, _ = command(t, m, line)
			}
			if strings.Contains(tt.name, "key") && len(tt.lines) == 0 {
				m, _ = send(t, m, tabKey)
			}
			key := press('q')
			if len(tt.lines) > 0 && tt.lines[0] == "map quit x" {
				key = press('x')
			}
			_, cmd := send(t, m, key)
			if !quits(t, cmd) {
				t.Errorf("did not quit; status %q", message(m))
			}
		})
	}
}

func TestSavingOnePartLeavesTheOthersUnsaved(t *testing.T) {
	m, _ := writeModel(t)
	m, _ = command(t, m, "set wpm=400")
	m, _ = command(t, m, "set colors.pivot=2")
	m, _ = command(t, m, "w -c")
	m, cmd := command(t, m, "q")
	if quits(t, cmd) {
		t.Fatal("quit with unsaved settings")
	}
	if got := message(m); !strings.Contains(got, "settings") || strings.Contains(got, "colors") {
		t.Errorf("status %q: want settings only", got)
	}
}

func TestQuitBangQuitsWithUnsavedChanges(t *testing.T) {
	m, fs := writeModel(t)
	m, _ = command(t, m, "set wpm=400")
	_, cmd := command(t, m, "q!")
	if !quits(t, cmd) {
		t.Error(":q! did not quit")
	}
	if len(fs.saves) != 0 {
		t.Error(":q! saved")
	}
}

func TestSetWithWriteAppliesAndSaves(t *testing.T) {
	tests := []struct {
		line  string
		parts SaveParts
	}{
		{"set wpm=400 -w", SaveParts{Settings: true}},
		{"set colors.pivot=2 -w", SaveParts{Colors: true}},
		{"set layout=dash -w", SaveParts{Layout: true}},
		{"set wpm 400 -w", SaveParts{Settings: true}},
		{"set -w wpm=400 colors.pivot=2", SaveParts{Colors: true, Settings: true}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m, fs := writeModel(t)
			m, _ = command(t, m, tt.line)
			if len(fs.saves) != 1 || fs.saves[0].Parts != tt.parts {
				t.Fatalf("saves %+v, want one of %+v; status %q", fs.saves, tt.parts, message(m))
			}
			if fs.vals["wpm"] == "300" && strings.Contains(tt.line, "wpm") {
				t.Error("the setting was not applied")
			}
			if got := message(m); !strings.Contains(got, "saved") {
				t.Errorf("status %q", got)
			}
		})
	}
}

func TestSetWithWriteChangesNothingWhenTheSetFails(t *testing.T) {
	m, fs := writeModel(t)
	m, _ = command(t, m, "set wpm=5000 -w")
	if len(fs.saves) != 0 || fs.vals["wpm"] != "300" {
		t.Errorf("saves %+v wpm %s", fs.saves, fs.vals["wpm"])
	}
	if got := message(m); !strings.Contains(got, "wpm") {
		t.Errorf("status %q", got)
	}
}

func TestSetWithWriteKeepsTheSettingWhenTheSaveFails(t *testing.T) {
	m, fs := writeModel(t)
	fs.fail = errors.New("disk full")
	m, _ = command(t, m, "set wpm=400 -w")
	if m.engine.Config().WPM != 400 {
		t.Error("the setting was not applied")
	}
	if got := message(m); !strings.Contains(got, "wpm=400") || !strings.Contains(got, "disk full") {
		t.Errorf("status %q", got)
	}
	if _, cmd := command(t, m, "q"); quits(t, cmd) {
		t.Error("quit though the change was not saved")
	}
}

func TestSetWithWriteNeedsASetting(t *testing.T) {
	m, fs := writeModel(t)
	m, _ = command(t, m, "set wpm? -w")
	if len(fs.saves) != 0 || !strings.Contains(message(m), "-w needs a setting to change") {
		t.Errorf("saves %d status %q", len(fs.saves), message(m))
	}
}

func TestDiscardReturnsToTheLastSave(t *testing.T) {
	m, fs := writeModel(t)
	m, _ = command(t, m, "set wpm=400")
	m, _ = command(t, m, "set colors.pivot=2")
	m, _ = command(t, m, "w -c") // colors saved: they are what :e! returns to
	m, _ = command(t, m, "set colors.pivot=9")
	m, _ = command(t, m, "set mode=page layout=dash")
	m, _ = command(t, m, "map quit x")
	m, _ = send(t, m, press('i'))
	m, _ = command(t, m, "e!")
	if got := message(m); !strings.Contains(got, "dropped") {
		t.Errorf("status %q", got)
	}
	if got := m.engine.Config().WPM; got != 300 {
		t.Errorf("speed %d, want the start's 300", got)
	}
	if fs.vals["colors.pivot"] != "2" || fs.vals["mode"] != "pivot" || fs.vals["layout"] != "quiet" {
		t.Errorf("host settings %v", fs.vals)
	}
	if m.mode != modePivot || m.preset().Name != "quiet" || m.stats {
		t.Errorf("mode %v layout %s stats %v", m.mode, m.preset().Name, m.stats)
	}
	if m.keymap["q"] != keys.Quit || m.keymap["x"] == keys.Quit {
		t.Error("the keys are still moved")
	}
	if _, cmd := send(t, m, press('q')); !quits(t, cmd) {
		t.Error("q does not quit after :e!")
	}
	if _, cmd := command(t, m, "q"); !quits(t, cmd) {
		t.Error(":q warns after :e!")
	}
}

func TestDiscardDropsWhatTheKeysChanged(t *testing.T) {
	m, _ := writeModel(t)
	m, _ = send(t, m, press('r'))
	m, _ = send(t, m, tabKey)
	m, _ = send(t, m, press('t'))
	m, _ = command(t, m, "e!")
	if m.mode != modePivot || m.preset().Name != "quiet" || m.treeOpen {
		t.Errorf("mode %v layout %s tree %v", m.mode, m.preset().Name, m.treeOpen)
	}
}

func TestDiscardKeepsThePlace(t *testing.T) {
	m, _ := writeModel(t)
	m, _ = send(t, m, press('w'))
	at := m.engine.Pos()
	m, _ = command(t, m, "set wpm=400")
	m, _ = command(t, m, "e!")
	if m.engine.Pos() != at {
		t.Errorf("place moved from %d to %d", at, m.engine.Pos())
	}
}

func TestSaveThenDiscardKeepsTheSaved(t *testing.T) {
	m, _ := writeModel(t)
	m, _ = command(t, m, "set mode=page layout=dash")
	m, _ = command(t, m, "w")
	m, _ = command(t, m, "set mode=ticker")
	m, _ = command(t, m, "e!")
	if m.mode != modePage || m.preset().Name != "dash" {
		t.Errorf("mode %v layout %s, want page and dash", m.mode, m.preset().Name)
	}
}

func TestNamedSaveLeavesTheUnsavedLayoutUnsaved(t *testing.T) {
	m, _ := writeModel(t)
	m, _ = command(t, m, "set layout=dash")
	m, _ = command(t, m, "w -l -n mine")
	if _, cmd := command(t, m, "q"); quits(t, cmd) {
		t.Error("saving a name saved the layout itself")
	}
}

func TestNoWarningWhereThereIsNoFileToSaveTo(t *testing.T) {
	m, fs := writeModel(t)
	fs.noTarget = errors.New("the config file is off for this run")
	m, _ = command(t, m, "set wpm=400")
	if _, cmd := command(t, m, "q"); !quits(t, cmd) {
		t.Error("warned about changes that cannot be saved")
	}
}
