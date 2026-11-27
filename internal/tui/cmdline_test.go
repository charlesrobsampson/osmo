package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// fakeSettings holds a few settings the way a host does: a value per name,
// refused when it is not one of the allowed ones, and a pacing built from them.
type fakeSettings struct {
	vals map[string]string
	sets int
}

func newFakeSettings() *fakeSettings {
	return &fakeSettings{vals: map[string]string{
		"wpm": "300", "comma_mult": "1.5", "mode": "pivot", "layout": "quiet",
		"colors.pivot": "1", "colors.tree_numbers": "244", "colors.tree_number_current": "1", "color": "auto", "tree_numbers": "off",
	}}
}

var fakeEnums = map[string][]string{
	"mode":   {"pivot", "ticker", "scroll", "page"},
	"layout": {"bare", "quiet", "guided", "dash", "cockpit", "pop"},
	"color":  {"auto", "always", "never"},

	"tree_numbers": {"off", "relative"},
}

func (f *fakeSettings) check(c Change) error {
	if _, ok := f.vals[c.Key]; !ok {
		return fmt.Errorf("unknown setting %q", c.Key)
	}
	if enum, ok := fakeEnums[c.Key]; ok && !slices.Contains(enum, c.Value) {
		return fmt.Errorf("%s: %q is not one of %s", c.Key, c.Value, strings.Join(enum, ", "))
	}
	if _, isNum := map[string]bool{"wpm": true, "colors.pivot": true, "colors.tree_numbers": true, "colors.tree_number_current": true, "comma_mult": true}[c.Key]; isNum {
		n, err := strconv.ParseFloat(c.Value, 64)
		if err != nil || n < 0 || n > 1000 {
			return fmt.Errorf("%s: %q is not a number from 0 to 1000", c.Key, c.Value)
		}
	}
	return nil
}

func (f *fakeSettings) Set(changes []Change) (Applied, error) {
	for _, c := range changes {
		if err := f.check(c); err != nil {
			return Applied{}, err
		}
	}
	for _, c := range changes {
		f.vals[c.Key] = c.Value
	}
	f.sets++
	wpm, _ := strconv.Atoi(f.vals["wpm"])
	comma, _ := strconv.ParseFloat(f.vals["comma_mult"], 64)
	pivot, _ := strconv.Atoi(f.vals["colors.pivot"])
	pacing := timing.DefaultConfig()
	pacing.WPM, pacing.CommaMult = wpm, comma
	theme := DefaultTheme()
	theme.Pivot = pivot
	theme.TreeNumbers, _ = strconv.Atoi(f.vals["colors.tree_numbers"])
	theme.TreeNumberCurrent, _ = strconv.Atoi(f.vals["colors.tree_number_current"])
	return Applied{
		Pacing: pacing, Mode: f.vals["mode"], Preset: f.vals["layout"],
		Theme: theme, Color: f.vals["color"] != "never", TreeNumbers: f.vals["tree_numbers"] == "relative",
	}, nil
}

func (f *fakeSettings) Get(key string) (string, error) {
	if key == "preset" {
		key = "layout"
	}
	v, ok := f.vals[key]
	if !ok {
		return "", fmt.Errorf("unknown setting %q", key)
	}
	return v, nil
}

func (f *fakeSettings) Doc(key string) (string, error) {
	if _, ok := f.vals[key]; !ok {
		return "", fmt.Errorf("unknown setting %q", key)
	}
	return key + " is a setting.", nil
}

func cmdModel(t *testing.T, opts Options) (Model, *fakeSettings) {
	t.Helper()
	fs := newFakeSettings()
	opts.Settings = fs
	return titled(t, 60, 10, opts), fs
}

// command types ":" and the line, and returns the model before Enter is
// pressed.
func typeLine(t *testing.T, m Model, line string) Model {
	t.Helper()
	m, _ = send(t, m, press(':'))
	for _, r := range line {
		m, _ = send(t, m, press(r))
	}
	return m
}

func command(t *testing.T, m Model, line string) (Model, tea.Cmd) {
	t.Helper()
	return send(t, typeLine(t, m, line), enter)
}

// message is what the status row says.
func message(m Model) string { return strings.TrimSpace(lastRow(m)) }

func TestSetAppliesLive(t *testing.T) {
	tests := []struct {
		line  string
		check func(*testing.T, Model)
	}{
		{"set wpm=450", func(t *testing.T, m Model) {
			if got := m.engine.Config().WPM; got != 450 {
				t.Errorf("speed %d", got)
			}
		}},
		{"set wpm 450", func(t *testing.T, m Model) {
			if got := m.engine.Config().WPM; got != 450 {
				t.Errorf("speed %d", got)
			}
		}},
		{"set comma_mult=2.5", func(t *testing.T, m Model) {
			if got := m.engine.Config().CommaMult; got != 2.5 {
				t.Errorf("comma %v", got)
			}
		}},
		{"set mode=page", func(t *testing.T, m Model) {
			if m.mode != modePage {
				t.Errorf("mode %v", m.mode)
			}
		}},
		{"set layout=dash", func(t *testing.T, m Model) {
			if got := m.preset().Name; got != "dash" {
				t.Errorf("layout %s", got)
			}
		}},
		{"set colors.pivot=33", func(t *testing.T, m Model) {
			if !strings.Contains(m.Render(), "38;5;33") {
				t.Errorf("the pivot did not turn 33:\n%q", m.Render())
			}
		}},
		{"set color=never", func(t *testing.T, m Model) {
			if strings.Contains(m.Render(), "\x1b") {
				t.Errorf("colors are still drawn:\n%q", m.Render())
			}
		}},
		{"set wpm=500 mode=page comma_mult=3", func(t *testing.T, m Model) {
			c := m.engine.Config()
			if c.WPM != 500 || c.CommaMult != 3 || m.mode != modePage {
				t.Errorf("speed %d comma %v mode %v", c.WPM, c.CommaMult, m.mode)
			}
		}},
		{":set  wpm=450", func(t *testing.T, m Model) {
			if got := m.engine.Config().WPM; got != 450 {
				t.Errorf("speed %d", got)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m, _ := cmdModel(t, Options{Color: true})
			before := m.engine.Pos()
			m, _ = command(t, m, tt.line)
			tt.check(t, m)
			if m.engine.Pos() != before {
				t.Errorf("the place moved from %d to %d", before, m.engine.Pos())
			}
			if m.search.prompting || ext[cmdState](m, cmdExt).open {
				t.Error("the prompt is still open")
			}
		})
	}
}

func TestSetOtherSettingKeepsTheSpeedTheKeysChose(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m, _ = send(t, m, press('f'))
	faster := m.engine.Config().WPM
	m, _ = command(t, m, "set comma_mult=2")
	if got := m.engine.Config().WPM; got != faster {
		t.Errorf("speed went from %d to %d", faster, got)
	}
	m, _ = command(t, m, "set wpm?")
	if want := fmt.Sprintf("wpm=%d", faster); !strings.Contains(message(m), want) {
		t.Errorf("status %q does not say %s", message(m), want)
	}
}

func TestSetKeepsThePanesTheKeysToggled(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m, _ = send(t, m, press('t'))
	was := m.treeOpen
	m, _ = command(t, m, "set wpm=400")
	if m.treeOpen != was {
		t.Error("an unrelated setting reset the panes")
	}
}

func TestInvalidInputChangesNothing(t *testing.T) {
	tests := []struct {
		line string
		say  string
	}{
		{"set wpm=abc", "not a number"},
		{"set wpm=5000", "not a number from 0 to 1000"},
		{"set wmp=300", `unknown setting "wmp"`},
		{"set mode=zigzag", `"zigzag" is not one of pivot, ticker, scroll, page`},
		{"set wpm=500 mode=zigzag", `"zigzag" is not one of`},
		{"set", "set what?"},
		{"set =5", "no setting name before ="},
		{"set wpm=500 mode?x=1", "unknown setting"},
		{"bogus", `unknown command "bogus"`},
		{"map nosuchaction x", `unknown action "nosuchaction"`},
		{"map quit h", "bound to both"},
		{"map quit ctrl+Q", "is not a key osmo reads"},
		{`set title="open`, "unterminated quote"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m, fs := cmdModel(t, Options{Color: true})
			wpm, comma, mode, preset, theme := m.engine.Config().WPM, m.engine.Config().CommaMult, m.mode, m.presetAt, m.opts.Theme
			km := keys.Bindings(m.keymap)
			vals := fmt.Sprint(fs.vals)

			m, cmd := command(t, m, tt.line)

			if !strings.Contains(message(m), tt.say) {
				t.Errorf("status %q does not say %q", message(m), tt.say)
			}
			c := m.engine.Config()
			if c.WPM != wpm || c.CommaMult != comma || m.mode != mode || m.presetAt != preset || m.opts.Theme != theme {
				t.Error("the reader changed")
			}
			if !slices.Equal(keys.Bindings(m.keymap), km) {
				t.Error("the keymap changed")
			}
			if fmt.Sprint(fs.vals) != vals {
				t.Errorf("the host's settings changed: %v", fs.vals)
			}
			if cmd != nil {
				t.Error("an invalid line returned a command")
			}
		})
	}
}

func TestQueryShowsTheValue(t *testing.T) {
	tests := []struct{ line, say string }{
		{"set mode?", "mode=pivot"},
		{"set mode", "mode=pivot"},
		{"set mode? layout?", "mode=pivot  layout=quiet"},
		{"set nope?", `unknown setting "nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m, fs := cmdModel(t, Options{})
			m, _ = command(t, m, tt.line)
			if got := message(m); !strings.Contains(got, tt.say) {
				t.Errorf("status %q does not say %q", got, tt.say)
			}
			if fs.sets != 0 {
				t.Error("a query changed a setting")
			}
		})
	}
}

func TestMap(t *testing.T) {
	m, _ := cmdModel(t, Options{})

	m, _ = command(t, m, "map quit x")
	if _, cmd := send(t, m, press('q')); cmd != nil {
		t.Error("q still quits after quit was moved to x")
	}
	_, cmd := send(t, m, press('x'))
	if cmd == nil {
		t.Fatal("x does not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("x did not return the quit message")
	}

	m, _ = command(t, m, "map quit")
	if got := message(m); !strings.Contains(got, "quit: x") {
		t.Errorf("status %q does not list the keys of quit", got)
	}

	m, _ = command(t, m, `map quit "Z Z" ctrl+c`)
	if _, cmd := send(t, m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); cmd == nil {
		t.Error("ctrl+c does not quit")
	}

	m, _ = command(t, m, "map slower none")
	if _, ok := m.keymap["s"]; ok {
		t.Error("none did not unbind slower")
	}
}

func TestQuitCommands(t *testing.T) {
	tests := []struct {
		line      string
		wantSaves int
	}{
		{"q", 1},
		{"q!", 0},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			saves := 0
			m, _ := cmdModel(t, Options{Save: func(int, int) error { saves++; return nil }})
			m.engine.Seek(3)
			m, cmd := command(t, m, tt.line)
			if cmd == nil {
				t.Fatal("no command")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Error("did not quit")
			}
			if saves != tt.wantSaves {
				t.Errorf("%d saves, want %d", saves, tt.wantSaves)
			}
			if m.Playing() {
				t.Error("still playing")
			}
		})
	}
}

func TestHelp(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m, _ = command(t, m, "help")
	if !helpOpen(m) {
		t.Error(":help did not open the help")
	}
	m, _ = send(t, m, escape)
	m, _ = command(t, m, "map")
	if !helpOpen(m) {
		t.Error(":map alone did not open the list of keys")
	}
	m, _ = send(t, m, escape)
	m, _ = command(t, m, "help wpm")
	if helpOpen(m) || !strings.Contains(message(m), "wpm is a setting.") {
		t.Errorf("status %q", message(m))
	}
	m, _ = command(t, m, "help nope")
	if !strings.Contains(message(m), `unknown setting "nope"`) {
		t.Errorf("status %q", message(m))
	}
}

func TestPromptTakesKeysAsText(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m, _ = send(t, m, space)
	if !m.Playing() {
		t.Fatal("space did not play")
	}
	m = typeLine(t, m, "q wpm")
	if m.Playing() {
		t.Error("the prompt did not pause the reader")
	}
	if got := message(m); got != ":q wpm_" {
		t.Errorf("prompt %q", got)
	}
	m, cmd := send(t, m, space)
	if cmd != nil || !strings.Contains(message(m), ":q wpm _") {
		t.Errorf("space was not text: %q", message(m))
	}
}

func TestPromptEditing(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m = typeLine(t, m, "set wpm=1x")
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if got := message(m); got != ":set wpm=1_" {
		t.Errorf("after backspace %q", got)
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if got := message(m); got != ":_" {
		t.Errorf("after ctrl+u %q", got)
	}
	m, _ = send(t, m, escape)
	if got := message(m); strings.HasPrefix(got, ":") {
		t.Errorf("esc left the prompt: %q", got)
	}
}

func TestEscCancelsWithoutRunning(t *testing.T) {
	m, fs := cmdModel(t, Options{})
	m = typeLine(t, m, "set wpm=999")
	m, _ = send(t, m, escape)
	if fs.sets != 0 || m.engine.Config().WPM == 999 {
		t.Error("esc ran the line")
	}
}

func TestPromptHistory(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m, _ = command(t, m, "set wpm=400")
	m, _ = command(t, m, "set mode=page")
	m, _ = send(t, m, press(':'))
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	m, _ = send(t, m, up)
	if got := message(m); got != ":set mode=page_" {
		t.Errorf("first up %q", got)
	}
	m, _ = send(t, m, up)
	if got := message(m); got != ":set wpm=400_" {
		t.Errorf("second up %q", got)
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	if got := message(m); got != ":_" {
		t.Errorf("down past the end %q", got)
	}
}

func TestMessageClearsAtTheNextKey(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m, _ = command(t, m, "set mode?")
	if message(m) == "" {
		t.Fatal("no message")
	}
	m, _ = send(t, m, press('x'))
	if got := message(m); strings.Contains(got, "mode=") {
		t.Errorf("message stayed: %q", got)
	}
}

func TestWithoutSettings(t *testing.T) {
	m := titled(t, 60, 10, Options{})
	m, _ = command(t, m, "set wpm=400")
	if !strings.Contains(message(m), "settings are not available here") {
		t.Errorf("status %q", message(m))
	}
	if m.engine.Config().WPM != timing.DefaultConfig().WPM {
		t.Error("the speed changed")
	}
	m, _ = command(t, m, "map quit x")
	if _, ok := m.keymap["x"]; ok {
		// map needs no host: it works on the model's own keymap
		return
	}
	t.Error("map did not work without settings")
}

func TestPromptFitsTheWidth(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m = resize(t, m, 12, 10)
	m = typeLine(t, m, "set title=a very long line indeed")
	for i, l := range screenLines(m) {
		if cellWidth(l) > 12 {
			t.Errorf("row %d is %d cells wide: %q", i, cellWidth(l), l)
		}
	}
	m, _ = send(t, m, enter)
	for i, l := range screenLines(m) {
		if cellWidth(l) > 12 {
			t.Errorf("row %d after Enter is %d cells wide: %q", i, cellWidth(l), l)
		}
	}
}

func TestSettingsErrorFromTheHostIsShown(t *testing.T) {
	m := titled(t, 60, 10, Options{Settings: failingSettings{newFakeSettings()}})
	m, _ = command(t, m, "set wpm=1")
	if !strings.Contains(message(m), "disk gone") {
		t.Errorf("status %q", message(m))
	}
}

type failingSettings struct{ *fakeSettings }

func (failingSettings) Set([]Change) (Applied, error) { return Applied{}, errors.New("disk gone") }

func TestPasteIntoThePrompt(t *testing.T) {
	m, _ := cmdModel(t, Options{})
	m, _ = send(t, m, press(':'))
	m, _ = send(t, m, tea.PasteMsg{Content: "set wpm=\n450\r\n"})
	if got := message(m); got != ":set wpm= 450 _" {
		t.Errorf("prompt %q", got)
	}
}

func TestQueryShowsWhatTheKeysChanged(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyPressMsg
		line string
		say  string
	}{
		{"mode key then mode?", press('r'), "set mode?", "mode=ticker"},
		{"mode key then mode", press('r'), "set mode", "mode=ticker"},
		{"layout key then layout?", tab, "set layout?", "layout=guided"},
		{"layout key then preset?", tab, "set preset?", "preset=guided"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := cmdModel(t, Options{})
			m, _ = send(t, m, tt.key)
			m, _ = command(t, m, tt.line)
			if got := message(m); !strings.Contains(got, tt.say) {
				t.Errorf("status %q does not say %q", got, tt.say)
			}
		})
	}
}
