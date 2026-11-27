package main

import (
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// liveSettings backs the reader's :set. It holds the config the reader was
// started with and changes only this copy, never the file.
type liveSettings struct {
	cfg    config.Config
	getenv func(string) string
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
		Blocks: opts.Blocks, SaveEvery: opts.SaveEvery,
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
