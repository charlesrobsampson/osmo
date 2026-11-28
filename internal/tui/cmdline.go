package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// Change is one setting given to :set.
type Change struct{ Key, Value string }

// Applied is the reader's settings after a change, built by the host from its
// own copy of the config. The model takes from it only what the changed keys
// stand for, so panes and speed the keys changed since start are kept.
type Applied struct {
	Pacing      timing.Config
	Mode        string
	Preset      string
	Theme       Theme
	Color       bool
	TitleMode   TitleMode
	Long        Long
	TreeNumbers bool
	LongLen     int
	Blocks      BlockSettings
	SaveEvery   time.Duration

	// Screen is the layout :set layout= chose by a saved name; nil when it
	// chose a preset or did not touch the layout.
	Screen *Screen

	// Note is said after the change, for a setting that waits for the next start.
	Note string
}

// Screen is a saved layout: a preset, the panes it shows (nil is the preset's
// own, empty is none) and how they are arranged (nil is the preset as it is).
type Screen struct {
	Preset      string
	Panes       []string
	Arrangement *layout.Arrangement
}

// Settings is what :set talks to. Set checks every change and applies all or
// none; it never writes a file.
type Settings interface {
	Set(changes []Change) (Applied, error)
	Get(key string) (string, error)
	Doc(key string) (string, error)
}

const cmdExt = "cmdline"

// cmdState is the prompt and the message of the last command. The zero value
// is closed and silent.
type cmdState struct {
	open    bool
	line    string
	history []string
	at      int // index in history while browsing; len(history) is a new line
	note    string
}

var pacingKeys = []string{"wpm", "comma_mult", "clause_mult", "long_sentence_words", "sentence_mult", "paragraph_mult",
	"long_word_len", "long_word_mult", "part_len", "block_seconds"}

func cmdOpen(m Model) bool { return ext[cmdState](m, cmdExt).open }

func (m *Model) openCommandLine() {
	m.peek = peek{} // the prompt takes every key, so peek cannot stay open under it
	m.endHold()
	m.stop()
	s := ext[cmdState](*m, cmdExt)
	s.open, s.line, s.at, s.note = true, "", len(s.history), ""
	setExt(m, cmdExt, s)
}

// commandKey handles a key while the prompt has the keys.
func (m Model) commandKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	s := ext[cmdState](m, cmdExt)
	switch msg.String() {
	case "ctrl+c":
		s.open = false
		setExt(&m, cmdExt, s)
		return m.act(keys.Quit)
	case "esc":
		s.open = false
	case "enter":
		s.open = false
		line := s.line
		if strings.TrimSpace(line) != "" && (len(s.history) == 0 || s.history[len(s.history)-1] != line) {
			s.history = append(slices.Clip(s.history), line)
		}
		setExt(&m, cmdExt, s)
		cmd, note := m.runCommand(line)
		s = ext[cmdState](m, cmdExt)
		if note != "" { // a command that said something itself, such as quit, keeps it
			s.note = note
		}
		setExt(&m, cmdExt, s)
		return m, cmd
	case "backspace":
		if r := []rune(s.line); len(r) > 0 {
			s.line = string(r[:len(r)-1])
		}
	case "ctrl+u":
		s.line = ""
	case "up", "ctrl+p":
		if len(s.history) > 0 {
			s.at = max(s.at-1, 0)
			s.line = s.history[s.at]
		}
	case "down", "ctrl+n":
		s.at = min(s.at+1, len(s.history))
		s.line = ""
		if s.at < len(s.history) {
			s.line = s.history[s.at]
		}
	default:
		s.line += msg.Text
	}
	setExt(&m, cmdExt, s)
	return m, nil
}

// runCommand does what the line says and returns what to tell the reader.
// Nothing it refuses changes the model.
func (m *Model) runCommand(line string) (tea.Cmd, string) {
	name, args, err := parseCommandLine(line)
	switch {
	case err != nil:
		return nil, err.Error()
	case name == "":
		return nil, ""
	}
	for _, c := range commands() {
		if c.name == name {
			return c.run(m, args)
		}
	}
	return nil, unknownCommand(name)
}

// say is the message under the reader, for what a command or key has to tell.
func (m *Model) say(text string) {
	s := ext[cmdState](*m, cmdExt)
	s.note = text
	setExt(m, cmdExt, s)
}

// setting is the value of a setting now. Speed, mode and layout are the
// reader's own, which their keys change, not the host's copy.
func (m Model) setting(key string) (string, error) {
	switch key {
	case "wpm":
		return strconv.Itoa(m.engine.Config().WPM), nil
	case "mode":
		return modeNames[m.mode], nil
	case "layout":
		if name := m.chosenLayout(); name != "" {
			return name, nil
		}
		return m.preset().Name, nil
	case "preset":
		return m.preset().Name, nil
	}
	return m.opts.Settings.Get(key)
}

var errNoSettings = errors.New("settings are not available here")

func (m *Model) set(args []string) string {
	if m.opts.Settings == nil {
		return errNoSettings.Error()
	}
	write := slices.Contains(args, "-w")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "-w" })
	items, err := parseSetArgs(args)
	if err != nil {
		return err.Error()
	}
	var changes []Change
	for _, it := range items {
		if it.assign {
			changes = append(changes, Change{it.key, it.value})
		} else if _, err := m.setting(it.key); err != nil {
			return err.Error()
		}
	}
	if write && len(changes) == 0 {
		return "-w needs a setting to change, as in :set wpm=400 -w"
	}
	note := ""
	if len(changes) > 0 {
		applied, err := m.opts.Settings.Set(changes)
		if err != nil {
			return err.Error()
		}
		m.apply(changes, applied)
		m.markChanged(partsOf(changes))
		note = applied.Note
	}
	shown := make([]string, 0, len(items)+1)
	for _, it := range items {
		v, err := m.setting(it.key)
		if err != nil {
			return err.Error()
		}
		shown = append(shown, it.key+"="+v)
	}
	if note != "" {
		shown = append(shown, note)
	}
	if write {
		msg, err := m.writeParts(partsOf(changes), "")
		if err != nil {
			msg = err.Error()
		}
		shown = append(shown, msg)
	}
	return strings.Join(shown, "  ")
}

// apply takes from a the settings the changes stand for.
func (m *Model) apply(changes []Change, a Applied) {
	pacing, speed := false, false
	for _, c := range changes {
		switch {
		case c.Key == "mode":
			m.mode = readMode(max(slices.Index(modeNames[:], a.Mode), 0))
		case c.Key == "layout" && a.Screen != nil:
			m.chooseLayout(c.Value, *a.Screen)
		case c.Key == "preset" || c.Key == "layout":
			if i := layout.PresetIndex(a.Preset); i >= 0 {
				m.setPreset(i)
			}
		case c.Key == "color":
			m.opts.Color = a.Color
		case c.Key == "title":
			m.opts.TitleMode = a.TitleMode
		case c.Key == "tree_numbers":
			m.opts.TreeNumbers = a.TreeNumbers
		case c.Key == "long" || c.Key == "long_len":
			m.opts.Long, m.opts.LongLen = a.Long, a.LongLen
		case c.Key == "follow.show":
			if s, ok := m.opts.Feed.(ShowSetter); ok {
				s.SetShow(c.Value)
			}
		case c.Key == "save_seconds":
			m.opts.SaveEvery = a.SaveEvery
		case c.Key == "theme" || strings.HasPrefix(c.Key, "colors."):
			m.opts.Theme = a.Theme
		case strings.HasPrefix(c.Key, "blocks."):
			*m = m.WithBlocks(a.Blocks)
		case slices.Contains(pacingKeys, c.Key):
			pacing = true
			speed = speed || c.Key == "wpm"
		}
	}
	if pacing {
		p := a.Pacing
		if !speed {
			p.WPM = m.engine.Config().WPM
		}
		m.engine.SetConfig(p)
	}
}

// mapKeys is :map. Alone it opens the list of keys; with an action it shows
// that action's keys, and with keys after it moves the action to them.
func (m *Model) mapKeys(args []string) string {
	if len(args) == 0 {
		m.openHelp(false)
		return ""
	}
	action := keys.Action(args[0])
	if !slices.Contains(keys.Actions(), action) {
		return fmt.Sprintf("unknown action %q; :map alone lists the keys", args[0])
	}
	if len(args) == 1 {
		return fmt.Sprintf("%s: %s", action, strings.Join(m.keysOf(action), " or "))
	}
	seqs := args[1:]
	if len(seqs) == 1 && seqs[0] == "none" {
		seqs = nil
	}
	km, err := keys.Rebind(m.keymap, action, seqs...)
	if err != nil {
		return err.Error()
	}
	*m = m.withKeymap(km)
	m.markChanged(SaveParts{Keys: true})
	return fmt.Sprintf("%s: %s", action, strings.Join(append([]string{}, m.keysOf(action)...), " or "))
}

// commandHelp is :help: the full help, or what one setting is.
func (m *Model) commandHelp(args []string) string {
	if len(args) == 0 || args[0] == "commands" {
		m.openHelp(len(args) > 0)
		return ""
	}
	if m.opts.Settings == nil {
		return errNoSettings.Error()
	}
	doc, err := m.opts.Settings.Doc(args[0])
	if err != nil {
		return err.Error()
	}
	return doc
}

// prompt is the line with a cursor, cut at its start to fit so the end being
// typed stays in view.
func (s cmdState) prompt(width int) string {
	tail := []rune(s.line)
	line := ":" + string(tail) + "_"
	for cellWidth(line) > width && len(tail) > 0 {
		tail = tail[1:]
		line = ":…" + string(tail) + "_"
	}
	return cond.Truncate(line, width, "")
}

func init() {
	register(feature{name: cmdExt,
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			s := ext[cmdState](m, cmdExt)
			if !s.open {
				if s.note != "" {
					s.note = ""
					setExt(&m, cmdExt, s)
				}
				return m, nil, false
			}
			next, cmd := m.commandKey(msg)
			return next, cmd, true
		},
		modal: cmdOpen,
		status: func(m Model) (string, string) {
			s := ext[cmdState](m, cmdExt)
			if s.open {
				return "", s.prompt(m.width)
			}
			return "", cond.Truncate(s.note, m.width, ellipsis)
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Command: func(m *Model) tea.Cmd {
				m.openCommandLine()
				return nil
			},
		}})
}
