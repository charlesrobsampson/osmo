package tui

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
)

// SaveParts say which groups of settings :w writes.
type SaveParts struct{ Layout, Colors, Keys, Settings bool }

func (p SaveParts) any() bool { return p.Layout || p.Colors || p.Keys || p.Settings }

func (p SaveParts) without(q SaveParts) SaveParts {
	return SaveParts{p.Layout && !q.Layout, p.Colors && !q.Colors, p.Keys && !q.Keys, p.Settings && !q.Settings}
}

func (p SaveParts) names() []string {
	var names []string
	for _, part := range []struct {
		on   bool
		name string
	}{{p.Layout, "layout"}, {p.Colors, "colors"}, {p.Keys, "keys"}, {p.Settings, "settings"}} {
		if part.on {
			names = append(names, part.name)
		}
	}
	return names
}

// SaveRequest is what the reader holds now, for a host to write to its config.
// Set tells a host the settings :set changed; the rest are the reader's own,
// which their keys change.
type SaveRequest struct {
	Parts SaveParts

	// Name saves the layout or theme under a name, with exactly one of Layout
	// and Colors in Parts; empty saves the settings themselves.
	Name string

	Mode   string
	Preset string
	Panes  []string // the panes shown: tree, stats, keys

	// Layout is the saved layout the screen still is, or empty when it was
	// chosen otherwise or changed since. Saving the layout part writes it as
	// the layout to start in.
	Layout string

	// Arrange is where the panes sit and how big they are, saved with the
	// layout.
	Arrange layout.Arrangement
	Keymap  keys.Keymap
}

// SaveResult says where the settings went and whether the file changed.
type SaveResult struct {
	Path  string
	Wrote bool
}

// Saver is what :w and :e! talk to, in a host that keeps a config file. A
// Settings that is also a Saver is asked to save; one that is not gets a
// message saying there is nowhere to save.
type Saver interface {
	// Target is where Save writes, or why there is no such place. A reader
	// with none does not warn about unsaved changes.
	Target() (string, error)

	// Save writes the parts, and holds the written values as what :e! returns
	// to. It checks them all and writes all or none.
	Save(SaveRequest) (SaveResult, error)

	// Revert returns the host's settings to what they were at the start or at
	// the last save, and lists the settings that changed.
	Revert() ([]Change, Applied, error)
}

const saveExt = "save"

// screenState is the panes and layout of the screen.
type screenState struct {
	presetAt          int
	tree, stats, keys bool
	tab               int
	arrange           layout.Arrangement
}

// saveState is what the session changed since it started or was last saved.
type saveState struct {
	// unsaved are the parts :set and :map changed. A layout or mode picked
	// with a key is not counted: those keys are for trying things out, and :w
	// saves where they left the reader.
	unsaved SaveParts

	// chosen is the saved layout picked by name and chosenScreen the screen it
	// made; the name stands only while the screen is still that one.
	chosen       string
	chosenScreen screenState

	// The reader as it was when last saved or started, for :e!.
	mode   readMode
	screen screenState
	keymap keys.Keymap
}

func (m Model) screen() screenState {
	return screenState{m.presetAt, m.treeOpen, m.stats, m.keysOpen, m.slotTab, m.arrange}
}

func (m *Model) setScreen(s screenState) {
	m.setPreset(s.presetAt)
	m.treeOpen, m.stats, m.keysOpen, m.slotTab = s.tree, s.stats, s.keys, s.tab
	m.arrange = s.arrange
}

// shownPanes lists the panes shown, in the order a layout file lists them.
func (m Model) shownPanes() []string {
	panes := []string{}
	if m.treeOpen {
		panes = append(panes, "tree")
	}
	switch {
	case m.preset().Tabbed && m.stats:
		panes = append(panes, strings.ToLower(slotTabs[m.slotTab]))
	case !m.preset().Tabbed && m.stats:
		panes = append(panes, "stats")
	}
	if !m.preset().Tabbed && m.keysOpen {
		panes = append(panes, "keys")
	}
	return panes
}

// showPanes shows exactly the panes listed. Where a preset keeps the stats and
// the keys in tabs of one slot, the first of them listed is the tab shown.
func (m *Model) showPanes(panes []string) {
	m.treeOpen, m.stats, m.keysOpen = false, false, false
	for _, p := range panes {
		switch {
		case p == "tree":
			m.treeOpen = true
		case m.preset().Tabbed && !m.stats:
			m.stats, m.slotTab = true, map[string]int{"stats": tabStats, "keys": tabKeys}[p]
		case !m.preset().Tabbed && p == "stats":
			m.stats = true
		case !m.preset().Tabbed && p == "keys":
			m.keysOpen = true
		}
	}
}

// chooseLayout makes the screen what a layout saved under name says.
func (m *Model) chooseLayout(name string, s Screen) {
	if i := layout.PresetIndex(s.Preset); i >= 0 {
		m.setPreset(i)
	}
	if s.Panes != nil {
		m.showPanes(s.Panes)
	}
	if s.Arrangement != nil {
		m.arrange = s.Arrangement.Clone()
	}
	chosen := screenState{m.presetAt, m.treeOpen, m.stats, m.keysOpen, m.slotTab, m.arrange.Clone()}
	st := ext[saveState](*m, saveExt)
	st.chosen, st.chosenScreen = name, chosen
	setExt(m, saveExt, st)
}

// chosenLayout is the name of the saved layout the screen still is, or "".
func (m Model) chosenLayout() string {
	s := ext[saveState](m, saveExt)
	if s.chosen != "" && reflect.DeepEqual(m.screen(), s.chosenScreen) {
		return s.chosen
	}
	return ""
}

// markSaved takes the reader as it is for what parts are, and forgets that
// they changed.
func (m *Model) markSaved(parts SaveParts) {
	s := ext[saveState](*m, saveExt)
	if parts.Layout {
		s.screen = m.screen()
	}
	if parts.Settings {
		s.mode = m.mode
	}
	if parts.Keys {
		s.keymap = m.keymap
	}
	s.unsaved = s.unsaved.without(parts)
	setExt(m, saveExt, s)
}

// partsOf are the parts of the config that the settings :set changed belong to.
func partsOf(changes []Change) SaveParts {
	var p SaveParts
	for _, c := range changes {
		switch {
		case c.Key == "preset" || c.Key == "layout":
			p.Layout = true
		case c.Key == "theme" || strings.HasPrefix(c.Key, "colors."):
			p.Colors = true
		default:
			p.Settings = true
		}
	}
	return p
}

// markChanged notes that :set or :map changed these parts.
func (m *Model) markChanged(parts SaveParts) {
	s := ext[saveState](*m, saveExt)
	s.unsaved = SaveParts{s.unsaved.Layout || parts.Layout, s.unsaved.Colors || parts.Colors,
		s.unsaved.Keys || parts.Keys, s.unsaved.Settings || parts.Settings}
	setExt(m, saveExt, s)
}

// unsavedWarning is what to tell a reader who quits with changes :w has not
// written, or "" when there are none or :w has nowhere to write them.
func (m Model) unsavedWarning() string {
	unsaved := ext[saveState](m, saveExt).unsaved
	saver, err := m.saver()
	if err != nil || !unsaved.any() {
		return ""
	}
	if _, err := saver.Target(); err != nil {
		return ""
	}
	return fmt.Sprintf("unsaved %s: :w to save", strings.Join(unsaved.names(), ", "))
}

func (m Model) saver() (Saver, error) {
	if m.opts.Settings == nil {
		return nil, errNoSettings
	}
	s, ok := m.opts.Settings.(Saver)
	if !ok {
		return nil, errors.New("there is no config file to save to here")
	}
	return s, nil
}

// write is :w. A failure is only a message: the reader goes on.
func (m *Model) write(args []string) string {
	parts, name, err := parseWriteArgs("w", args)
	if err != nil {
		return err.Error()
	}
	msg, err := m.writeParts(parts, name)
	if err != nil {
		return err.Error()
	}
	return msg
}

// writeParts saves the parts and returns what to tell the reader, or the
// reason it did not save.
func (m *Model) writeParts(parts SaveParts, name string) (string, error) {
	saver, err := m.saver()
	if err != nil {
		return "", err
	}
	res, err := saver.Save(SaveRequest{Parts: parts, Name: name, Mode: modeNames[m.mode],
		Preset: m.preset().Name, Panes: m.shownPanes(), Layout: m.chosenLayout(), Arrange: m.arrange, Keymap: m.keymap})
	if err != nil {
		return "", err
	}
	what := strings.Join(parts.names(), ", ")
	if name != "" {
		what += " " + name
	} else {
		m.markSaved(parts)
	}
	if !res.Wrote {
		return fmt.Sprintf("nothing new to save for %s: %s is up to date", what, res.Path), nil
	}
	return fmt.Sprintf("saved %s to %s", what, res.Path), nil
}

// discard is :e!: back to the settings, keys and layout of the start or the
// last save.
func (m *Model) discard() string {
	saver, err := m.saver()
	if err != nil {
		return err.Error()
	}
	changes, applied, err := saver.Revert()
	if err != nil {
		return err.Error()
	}
	m.apply(changes, applied)
	s := ext[saveState](*m, saveExt)
	m.mode = s.mode
	m.setScreen(s.screen)
	*m = m.withKeymap(s.keymap)
	s.unsaved = SaveParts{}
	setExt(m, saveExt, s)
	return "dropped the changes since the last save"
}

// parseWriteArgs reads the words after :w, or after :wq and :x, which are named
// in the messages and do not take -n: part flags, --all, and -n name.
func parseWriteArgs(cmd string, args []string) (parts SaveParts, name string, err error) {
	all := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-l":
			parts.Layout = true
		case "-c":
			parts.Colors = true
		case "-k":
			parts.Keys = true
		case "-s":
			parts.Settings = true
		case "--all":
			all = true
		case "-n":
			if cmd != "w" {
				return parts, "", fmt.Errorf("-n saves a named layout or theme and does not quit: use :w -l -n name, then :q")
			}
			if i+1 >= len(args) {
				return parts, "", errors.New("-n wants a name: :w -l -n work")
			}
			i++
			name = args[i]
		default:
			return parts, "", fmt.Errorf("unknown flag %q; :%s takes -l (layout) -c (colors) -k (keys) -s (settings) --all%s", args[i], cmd, map[bool]string{true: " and -n name"}[cmd == "w"])
		}
	}
	switch {
	case all && (parts.any() || name != ""):
		return parts, "", errors.New("--all saves everything and cannot be combined with -l -c -k -s or -n")
	case all || !parts.any() && name == "":
		return SaveParts{true, true, true, true}, "", nil
	case name != "" && !(parts.Layout != parts.Colors && !parts.Keys && !parts.Settings):
		return parts, "", errors.New("-n names a layout or a theme: give exactly one of -l or -c with it")
	}
	return parts, name, nil
}
