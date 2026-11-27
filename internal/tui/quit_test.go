package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// quitModel is a reader with a config file that counts the places it was told
// to remember.
func quitModel(t *testing.T) (Model, *fileSettings, *int) {
	t.Helper()
	fs := newFileSettings()
	places := new(int)
	return titled(t, 80, 10, Options{Settings: fs, Save: func(int, int) error { *places++; return nil }}), fs, places
}

func TestQuitKeyTwiceQuitsWithUnsavedChanges(t *testing.T) {
	tests := []struct {
		name   string
		setup  []string
		second tea.Msg
		quits  bool
	}{
		{"q then q", []string{"set wpm=400"}, press('q'), true},
		{"q then another key", []string{"set wpm=400"}, press('r'), false},
		{"a resize between does not cancel the offer", []string{"set wpm=400"}, nil, true},
		{"remapped key twice", []string{"set wpm=400", "map quit x"}, press('x'), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, fs, places := quitModel(t)
			for _, line := range tt.setup {
				m, _ = command(t, m, line)
			}
			first := press('q')
			if strings.Contains(strings.Join(tt.setup, " "), "map quit x") {
				first = press('x')
			}
			m, cmd := send(t, m, first)
			if quits(t, cmd) {
				t.Fatal("the first press quit")
			}
			if got := message(m); !strings.Contains(got, string(first.Code)+" again") {
				t.Errorf("status %q does not offer %q again", got, string(first.Code))
			}
			if tt.second == nil {
				m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 10})
				tt.second = first
			}
			_, cmd = send(t, m, tt.second)
			if got := quits(t, cmd); got != tt.quits {
				t.Errorf("second key quit = %v, want %v", got, tt.quits)
			}
			if len(fs.saves) != 0 {
				t.Error("quitting twice saved the config")
			}
			if tt.quits && *places == 0 {
				t.Error("the place was not saved")
			}
		})
	}
}

func TestQuitOfferEndsAtTheNextKey(t *testing.T) {
	m, _, _ := quitModel(t)
	m, _ = command(t, m, "set wpm=400")
	m, _ = send(t, m, press('q'))
	m, _ = send(t, m, press('r')) // cancels the offer and acts
	if got := message(m); strings.Contains(got, "again") {
		t.Errorf("status %q still offers", got)
	}
	m, cmd := send(t, m, press('q'))
	if quits(t, cmd) {
		t.Fatal("q quit after another key cancelled the offer")
	}
	if got := message(m); !strings.HasPrefix(got, "unsaved ") {
		t.Errorf("status %q: want the warning again", got)
	}
}

func TestQuitKeyQuitsAtOnceWithNothingUnsaved(t *testing.T) {
	m, _, _ := quitModel(t)
	_, cmd := send(t, m, press('q'))
	if !quits(t, cmd) {
		t.Error("q did not quit")
	}
}

func TestColonQDoesNotQuitOnTheSecondTry(t *testing.T) {
	m, _, _ := quitModel(t)
	m, _ = command(t, m, "set wpm=400")
	m, _ = send(t, m, press('q'))
	m, cmd := command(t, m, "q")
	if quits(t, cmd) {
		t.Error(":q quit on the offer of the key")
	}
}

func TestWriteQuitCommands(t *testing.T) {
	all := SaveParts{true, true, true, true}
	tests := []struct {
		name  string
		setup []string
		line  string
		quit  bool
		saves []SaveParts
		say   string
	}{
		{"wq saves all then quits", []string{"set wpm=400"}, "wq", true, []SaveParts{all}, ""},
		{"wq with nothing changed still writes", nil, "wq", true, []SaveParts{all}, ""},
		{"wqa is wq", []string{"set wpm=400"}, "wqa", true, []SaveParts{all}, ""},
		{"wq with a part", []string{"set wpm=400", "set colors.pivot=2"}, "wq -c", true, []SaveParts{{Colors: true}}, ""},
		{"wq with parts", nil, "wq -l -k", true, []SaveParts{{Layout: true, Keys: true}}, ""},
		{"x with changes saves them", []string{"set wpm=400"}, "x", true, []SaveParts{all}, ""},
		{"x with nothing changed does not write", nil, "x", true, nil, ""},
		{"x with a part that is clean does not write", []string{"set wpm=400"}, "x -c", true, nil, ""},
		{"x with the part that changed writes it", []string{"set colors.pivot=2"}, "x -c", true, []SaveParts{{Colors: true}}, ""},
		{"wq unknown flag", []string{"set wpm=400"}, "wq -z", false, nil, `unknown flag "-z"; :wq takes`},
		{"x unknown flag", nil, "x -z", false, nil, `unknown flag "-z"; :x takes`},
		{"wq with a name", nil, "wq -l -n work", false, nil, "-n"},
		{"x with a name", nil, "x -c -n night", false, nil, "-n"},
		{"qa quits when nothing is unsaved", nil, "qa", true, nil, ""},
		{"qa warns with unsaved", []string{"set wpm=400"}, "qa", false, nil, "unsaved settings"},
		{"qa! quits with unsaved", []string{"set wpm=400"}, "qa!", true, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, fs, _ := quitModel(t)
			for _, line := range tt.setup {
				m, _ = command(t, m, line)
			}
			m, cmd := command(t, m, tt.line)
			if got := quits(t, cmd); got != tt.quit {
				t.Errorf("quit = %v, want %v; status %q", got, tt.quit, message(m))
			}
			var got []SaveParts
			for _, s := range fs.saves {
				got = append(got, s.Parts)
			}
			if len(got) != len(tt.saves) || (len(got) > 0 && got[0] != tt.saves[0]) {
				t.Errorf("saved %+v, want %+v", got, tt.saves)
			}
			if tt.say != "" && !strings.Contains(message(m), tt.say) {
				t.Errorf("status %q does not say %q", message(m), tt.say)
			}
		})
	}
}

func TestWriteQuitFailureKeepsTheReaderOpen(t *testing.T) {
	for _, line := range []string{"wq", "wqa", "x"} {
		t.Run(line, func(t *testing.T) {
			m, fs, _ := quitModel(t)
			m, _ = command(t, m, "set wpm=400")
			fs.fail = errors.New("not saved: disk full")
			m, cmd := command(t, m, line)
			if quits(t, cmd) {
				t.Fatal("quit after a failed save")
			}
			if got := message(m); !strings.Contains(got, "not saved: disk full") {
				t.Errorf("status %q does not say why", got)
			}
			fs.fail = nil
			m, _ = send(t, m, press('q'))
			if got := message(m); !strings.HasPrefix(got, "unsaved ") {
				t.Errorf("the changes were marked saved: status %q", got)
			}
		})
	}
}

func TestWriteQuitWithoutAConfigFile(t *testing.T) {
	m := titled(t, 80, 10, Options{Settings: newFakeSettings()})
	m, cmd := command(t, m, "wq")
	if quits(t, cmd) || !strings.Contains(message(m), "no config file to save to") {
		t.Errorf(":wq quit or was silent: %q", message(m))
	}
	if _, cmd = command(t, m, "x"); !quits(t, cmd) {
		t.Error(":x had nothing to save and did not quit")
	}
}

func TestThePlaceIsSavedOnEveryQuitButBang(t *testing.T) {
	tests := []struct {
		name  string
		setup []string
		quit  func(*testing.T, Model) tea.Cmd
		saved bool
	}{
		{"q", nil, func(t *testing.T, m Model) tea.Cmd { _, c := send(t, m, press('q')); return c }, true},
		{"q q", []string{"set wpm=400"}, func(t *testing.T, m Model) tea.Cmd {
			m, _ = send(t, m, press('q'))
			_, c := send(t, m, press('q'))
			return c
		}, true},
		{":wq", []string{"set wpm=400"}, func(t *testing.T, m Model) tea.Cmd { _, c := command(t, m, "wq"); return c }, true},
		{":x", []string{"set wpm=400"}, func(t *testing.T, m Model) tea.Cmd { _, c := command(t, m, "x"); return c }, true},
		{":x clean", nil, func(t *testing.T, m Model) tea.Cmd { _, c := command(t, m, "x"); return c }, true},
		{":qa", nil, func(t *testing.T, m Model) tea.Cmd { _, c := command(t, m, "qa"); return c }, true},
		{":q!", []string{"set wpm=400"}, func(t *testing.T, m Model) tea.Cmd { _, c := command(t, m, "q!"); return c }, false},
		{":qa!", []string{"set wpm=400"}, func(t *testing.T, m Model) tea.Cmd { _, c := command(t, m, "qa!"); return c }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, places := quitModel(t)
			m, _ = send(t, m, press('l')) // move on, so the place differs from the start
			for _, line := range tt.setup {
				m, _ = command(t, m, line)
			}
			if !quits(t, tt.quit(t, m)) {
				t.Fatal("did not quit")
			}
			if got := *places > 0; got != tt.saved {
				t.Errorf("place saved = %v, want %v", got, tt.saved)
			}
		})
	}
}

func TestHelpAndUnknownCommandListTheQuitCommands(t *testing.T) {
	m := helpCommands(t, 100, 120, false)
	got := m.Render()
	for _, want := range []string{":wq [", ":x [", ":qa", ":qa!", ":wqa"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing from :help commands", want)
		}
	}
	for _, name := range []string{"wq", "x", "qa", "qa!", "wqa"} {
		if !strings.Contains(unknownCommand("nope"), name) {
			t.Errorf("unknown-command message lacks %q", name)
		}
	}
}

func TestCtrlCOffersToQuitFromEveryScreen(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	tests := []struct {
		name   string
		open   func(*testing.T, Model) Model
		second tea.KeyPressMsg
	}{
		{"the prompt", func(t *testing.T, m Model) Model { return typeLine(t, m, "se") }, press('q')},
		{"the marks list", func(t *testing.T, m Model) Model { return typed(t, m, "M") }, press('q')},
		{"the search prompt", func(t *testing.T, m Model) Model { return typed(t, m, "/") }, ctrlC}, // q is text there
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := quitModel(t)
			m, _ = command(t, m, "set wpm=400")
			m = tt.open(t, m)
			m, cmd := send(t, m, ctrlC)
			if quits(t, cmd) || !strings.HasPrefix(message(m), "unsaved ") {
				t.Fatalf("ctrl+c quit or did not warn: %q", message(m))
			}
			if _, cmd = send(t, m, tt.second); !quits(t, cmd) {
				t.Error("the quit key right after ctrl+c did not quit")
			}
		})
	}
}
