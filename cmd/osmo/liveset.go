package main

import (
	"fmt"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// liveSettings backs the reader's :set, :w and :e!. :set changes only cfg, the
// copy the reader holds; only Save writes the file. base is cfg as it was at
// the start or the last save, which Revert goes back to.
type liveSettings struct {
	cfg    config.Config
	base   config.Config
	getenv func(string) string

	// path is the config file, or pathErr says why :w has none.
	path    string
	pathErr error
}

func (s *liveSettings) Set(changes []tui.Change) (tui.Applied, error) {
	next := s.cfg
	for _, c := range changes {
		var err error
		if next, err = config.Set(next, c.Key, c.Value); err != nil {
			return tui.Applied{}, err
		}
	}
	s.cfg = next
	return s.applied(changes), nil
}

// applied is the reader's settings from the current config; changes are what
// was just changed, for the note.
func (s *liveSettings) applied(changes []tui.Change) tui.Applied {
	opts := readerOptions(s.cfg)
	color, _ := screenCaps(s.cfg, s.getenv)
	applied := tui.Applied{
		Pacing: timingConfig(s.cfg), Mode: s.cfg.Mode, Preset: s.cfg.Preset, Theme: opts.Theme,
		Color: color, TitleMode: opts.TitleMode, Long: opts.Long, LongLen: opts.LongLen,
		Blocks: opts.Blocks, SaveEvery: opts.SaveEvery, TreeNumbers: opts.TreeNumbers,
	}
	if l, ok := s.cfg.SavedLayout(s.cfg.Layout); ok {
		applied.Screen = &tui.Screen{Preset: s.cfg.Preset, Panes: l.Panes, Arrangement: arrangementOf(s.cfg.Arrange)}
	}
	for _, c := range changes {
		if c.Key == "alt_screen" {
			applied.Note = "alt_screen is read when osmo starts"
		}
	}
	return applied
}

func (s *liveSettings) Get(key string) (string, error) { return config.Get(s.cfg, key) }

func (s *liveSettings) Doc(key string) (string, error) { return config.Doc(key) }

// Target is the config file :w writes, or why there is none.
func (s *liveSettings) Target() (string, error) { return s.path, s.pathErr }

// Save writes the parts to the config file. The keymap is checked for clashes
// before anything is written, and what is written becomes what Revert returns to.
func (s *liveSettings) Save(req tui.SaveRequest) (tui.SaveResult, error) {
	if s.pathErr != nil {
		return tui.SaveResult{}, s.pathErr
	}
	cfg := s.cfg
	cfg.Mode, cfg.Preset, cfg.Arrange = req.Mode, req.Preset, arrangementFile(req.Arrange)
	if req.Parts.Layout {
		cfg.Layout = req.Layout
	}
	if req.Parts.Keys {
		preset, _ := cfg.KeyBindings()
		bind, err := keys.Overrides(preset, req.Keymap)
		if err == nil {
			_, err = keys.FromConfig(preset, bind)
		}
		if err != nil {
			return tui.SaveResult{}, fmt.Errorf("not saved: keys: %w", err)
		}
		cfg.Keys = &config.Keys{Preset: preset, Bind: bind}
	}
	parts := config.Part(0)
	for _, p := range []struct {
		on   bool
		part config.Part
	}{{req.Parts.Layout, config.PartLayout}, {req.Parts.Colors, config.PartColors},
		{req.Parts.Keys, config.PartKeys}, {req.Parts.Settings, config.PartSettings}} {
		if p.on {
			parts |= p.part
		}
	}
	wrote, err := config.Save(s.path, config.Snapshot{Config: cfg, Panes: req.Panes}, parts, req.Name)
	if err != nil {
		return tui.SaveResult{}, err
	}
	if req.Name == "" {
		s.base = s.base.Take(cfg, parts)
	} else if saved, err := config.Load(s.path); err == nil {
		// So that what was just saved can be chosen without a restart. Save
		// read the file a moment ago, so this fails only if it changed since;
		// the reader then keeps the names it had.
		s.cfg.Named, s.base.Named = saved.Named, saved.Named
	}
	return tui.SaveResult{Path: s.path, Wrote: wrote}, nil
}

// Revert returns the settings to the start or the last save, and lists the
// ones that differ now.
func (s *liveSettings) Revert() ([]tui.Change, tui.Applied, error) {
	var changes []tui.Change
	for _, name := range config.Names() {
		now, _ := config.Get(s.cfg, name)
		if was, _ := config.Get(s.base, name); was != now {
			changes = append(changes, tui.Change{Key: name, Value: was})
		}
	}
	s.cfg = s.base
	return changes, s.applied(changes), nil
}
