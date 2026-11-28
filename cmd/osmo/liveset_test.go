package main

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// command types a command line into the started reader and returns the model
// after Enter, with the command it returned.
func command(t *testing.T, m tea.Model, line string) (tea.Model, tea.Cmd) {
	t.Helper()
	m, _ = m.Update(tea.KeyPressMsg{Code: ':', Text: ":"})
	for _, r := range line {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
}

func lastLine(m tea.Model) string {
	rows := strings.Split(m.View().Content, "\n")
	return strings.TrimSpace(rows[len(rows)-1])
}

func startedReader(t *testing.T, cfg string, vars map[string]string) (configured, tea.Model) {
	t.Helper()
	c := runConfigured(t, cfg, vars, write(t, "a.md", timedText))
	if c.f.started == nil {
		t.Fatalf("the reader did not start: code %d, stderr %q", c.code, c.stderr)
	}
	m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	return c, m
}

func TestCommandLineSetUsesTheConfigsLimits(t *testing.T) {
	tests := []struct {
		line string
		say  string
	}{
		{"set wpm=450", "wpm=450"},
		{"set wpm=0", "wpm: 0 is out of range: must be from 1 to 2000"},
		{"set wpm=fast", "wpm: want a whole number"},
		{"set mode=zigzag", `mode: "zigzag" is not one of pivot, ticker, scroll, page`},
		{"set layout=huge", `"huge" is not one of bare, quiet, guided, dash, cockpit, pop`},
		{"set wmp=450", `unknown setting "wmp"; did you mean wpm?`},
		{"set pivot=3", "did you mean colors.pivot?"},
		{"set colors.pivot=300", "colors.pivot: 300 is out of range: must be from 0 to 255"},
		{"set comma_mult=2 mode=zigzag", "is not one of"},
		{"set layout?", "layout=quiet"},
		{"set colors.word?", "colors.word=-1"},
		{"set alt_screen=never", "alt_screen is read when osmo starts"},
		{"help comma_mult", "How many times longer a word is shown after a comma"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			_, m := startedReader(t, "", nil)
			m, _ = command(t, m, tt.line)
			if got := lastLine(m); !strings.Contains(got, tt.say) {
				t.Errorf("status %q does not say %q", got, tt.say)
			}
		})
	}
}

func TestCommandLineChangesTheTimeLeftAndTheColors(t *testing.T) {
	_, m := startedReader(t, "", nil)
	slow := timeLeft(t, m.View().Content)
	m, _ = command(t, m, "set wpm=600")
	m, _ = m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"}) // an unbound key clears the message
	if fast := timeLeft(t, m.View().Content); fast >= slow {
		t.Errorf("time left %v at 600 wpm, was %v at the default", fast, slow)
	}

	// no color: NO_COLOR is set by the harness
	if strings.Contains(m.View().Content, "\x1b") {
		t.Fatal("colors drawn under NO_COLOR")
	}
	m, _ = command(t, m, "set color=always colors.pivot=33")
	if !strings.Contains(m.View().Content, "38;5;33") {
		t.Errorf("the pivot did not turn 33:\n%q", m.View().Content)
	}
}

func TestCommandLineNeverWritesTheConfigFile(t *testing.T) {
	const cfg = `{"wpm": 250}`
	c, m := startedReader(t, cfg, nil)
	command(t, m, "set wpm=500")
	if got, err := os.ReadFile(c.file); err != nil || string(got) != cfg {
		t.Errorf("config file is now %q, %v", got, err)
	}
}

func TestCommandLineQuitsLikeTheKey(t *testing.T) {
	_, m := startedReader(t, "", nil)
	_, cmd := command(t, m, "q")
	if cmd == nil {
		t.Fatal(":q returned no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error(":q did not quit")
	}
}

func TestTreeNumbersFromFileAndSet(t *testing.T) {
	hasZero := func(m tea.Model) bool {
		for _, row := range strings.Split(m.View().Content, "\n") {
			if strings.HasPrefix(row, ">*0 ") || strings.HasPrefix(row, "> 0 ") {
				return true
			}
		}
		return false
	}
	open := func(m tea.Model) tea.Model {
		m, _ = m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
		return m
	}
	_, m := startedReader(t, `{"tree_numbers": "relative"}`, nil)
	if m = open(m); !hasZero(m) {
		t.Errorf("the file asked for relative numbers:\n%s", m.View().Content)
	}
	m, _ = command(t, m, "set tree_numbers=off")
	if hasZero(m) {
		t.Errorf("numbers still shown after :set tree_numbers=off:\n%s", m.View().Content)
	}
	m, _ = command(t, m, "set tree_numbers=relative")
	if !hasZero(m) {
		t.Errorf("no numbers after :set tree_numbers=relative:\n%s", m.View().Content)
	}
	_, m = startedReader(t, `{}`, nil)
	if m = open(m); hasZero(m) {
		t.Errorf("numbers shown by default:\n%s", m.View().Content)
	}
}

func TestCommandLineSetsTheClausePauses(t *testing.T) {
	c := runConfigured(t, `{"wpm": 60}`, nil, write(t, "a.md", clauseText))
	if c.f.started == nil {
		t.Fatalf("the reader did not start: code %d, stderr %q", c.code, c.stderr)
	}
	m, _ := c.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	base := timeLeft(t, m.View().Content)
	m, _ = command(t, m, "set clause_mult=1")
	m, _ = m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if got := timeLeft(t, m.View().Content); got >= base {
		t.Errorf("time left %v with clause_mult=1, was %v", got, base)
	}
	m, _ = command(t, m, "set long_sentence_words=-1")
	if got := lastLine(m); !strings.Contains(got, "long_sentence_words") {
		t.Errorf("a negative limit was not refused: %q", got)
	}
}
