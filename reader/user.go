package reader

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/state"
)

// UserOptions are the options the person's own osmo config gives: the file
// the osmo program reads. See OptionsFromEnv.
func UserOptions() (Options, error) { return OptionsFromEnv(os.Getenv, os.UserHomeDir) }

// OptionsFromEnv finds the config file as the osmo program does,
// $XDG_CONFIG_HOME/osmo/config.json (when absolute) or
// <home>/.config/osmo/config.json, and reads it with OptionsFromConfig. With
// no file, or no home to look in, the options are osmo's defaults. Color
// follows the file's color setting; auto is on for a TERM that is set and not
// dumb, when NO_COLOR is empty. A nil getenv or home reads nothing.
func OptionsFromEnv(getenv func(string) string, home func() (string, error)) (Options, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if home == nil {
		home = func() (string, error) { return "", nil }
	}
	path, err := config.Path(getenv, home)
	if err != nil {
		path = ""
	}
	return optionsFrom(path, getenv)
}

// OptionsFromConfig reads the config file at path. A missing file gives
// osmo's defaults; a file that cannot be read as the osmo program reads it
// gives the error osmo prints, which names the file, line and key. Color is
// on only when the file says always: with no environment to ask, auto is left
// to the host.
func OptionsFromConfig(path string) (Options, error) { return optionsFrom(path, nil) }

func optionsFrom(path string, getenv func(string) string) (Options, error) {
	cfg := config.Default()
	if path != "" {
		var err error
		if cfg, err = config.Load(path); err != nil {
			return Options{}, err
		}
	}
	preset, bind := cfg.KeyBindings()
	if _, err := keys.FromConfig(preset, bind); err != nil {
		return Options{}, fmt.Errorf("config file: keys: %w", err)
	}
	c := cfg.Colors
	return Options{
		WPM:       cfg.WPM,
		Mode:      cfg.Mode,
		Preset:    cfg.Preset,
		SaveEvery: time.Duration(cfg.SaveSeconds * float64(time.Second)),
		Color:     colorOn(cfg.Color, getenv),
		Theme: &Theme{
			Word: c.Word, Pivot: c.Pivot, Guide: c.Guide, Context: c.Context, Status: c.Status,
			Title: c.Title, Keyword: c.Keyword, String: c.String, Number: c.Number, Comment: c.Comment,
			Frame: c.Frame, TreeNumbers: c.TreeNumbers, TreeNumberCurrent: c.TreeNumberCurrent,
			Decision: c.Decision, Guess: c.Guess,
		},
		Pacing: &Pacing{
			CommaMult: cfg.CommaMult, ClauseMult: cfg.ClauseMult, SentenceMult: cfg.SentenceMult,
			ParagraphMult: cfg.ParagraphMult, LongWordLen: cfg.LongWordLen, LongWordMult: cfg.LongWordMult,
			PartLen: cfg.PartLen, BlockSeconds: cfg.BlockSeconds, LongSentenceWords: cfg.LongSentenceWords,
		},
		Blocks: map[string]string{
			"table": cfg.BlockTable, "code": cfg.BlockCode, "image": cfg.BlockImage, "diagram": cfg.BlockDiagram,
		},
		KeyPreset: preset,
		Keys:      bind,
	}, nil
}

func colorOn(setting string, getenv func(string) string) bool {
	switch {
	case setting == "always":
		return true
	case setting == "never", getenv == nil:
		return false
	}
	term := getenv("TERM")
	return term != "" && term != "dumb" && getenv("NO_COLOR") == ""
}

// UserStore keeps positions where the osmo program does, under
// $XDG_STATE_HOME/osmo or ~/.local/state/osmo, so a host and osmo share the
// place in a file (keyed by its absolute path, symlinks resolved). nil when
// there is no home to keep them in, which Options.Store takes as keeping
// nothing. A host keeps its own Store for documents that are not files.
func UserStore() Store { return UserStoreFrom(os.Getenv, os.UserHomeDir) }

// UserStoreFrom is UserStore with the environment and home given.
func UserStoreFrom(getenv func(string) string, home func() (string, error)) Store {
	dir := state.DefaultStoreFrom(getenv, home).Dir
	if dir == "" {
		return nil
	}
	return DirStore(dir)
}

// Over returns the options o sets, on top of base: o is the host's, base the
// user's. A field is set when it is not its zero value: a non-empty string, a
// non-zero number, a non-nil pointer, function or interface, a true bool.
// Keys and Blocks merge per action and per kind, and an empty key list in o
// unbinds the action. Theme and Pacing are replaced whole. Plain beats Color.
// Neither argument is changed.
func (o Options) Over(base Options) Options {
	r := base
	r.ID, r.Key, r.ImageDir = cmp.Or(o.ID, base.ID), cmp.Or(o.Key, base.Key), cmp.Or(o.ImageDir, base.ImageDir)
	r.WPM, r.Mode, r.Preset = cmp.Or(o.WPM, base.WPM), cmp.Or(o.Mode, base.Mode), cmp.Or(o.Preset, base.Preset)
	r.KeyPreset, r.SaveEvery = cmp.Or(o.KeyPreset, base.KeyPreset), cmp.Or(o.SaveEvery, base.SaveEvery)
	r.Mouse, r.KeyRelease, r.Markdown = o.Mouse || base.Mouse, o.KeyRelease || base.KeyRelease, o.Markdown || base.Markdown
	r.Plain = o.Plain || base.Plain
	r.Color = (o.Color || base.Color) && !r.Plain
	if o.Store != nil {
		r.Store = o.Store
	}
	if o.Clock != nil {
		r.Clock = o.Clock
	}
	if o.Log != nil {
		r.Log = o.Log
	}
	if o.Clipboard != nil {
		r.Clipboard = o.Clipboard
	}
	if o.Viewer != nil {
		r.Viewer = o.Viewer
	}
	if o.ImageResolver != nil {
		r.ImageResolver = o.ImageResolver
	}
	if o.OsmoProgramTune != nil {
		r.OsmoProgramTune = o.OsmoProgramTune
	}
	if o.Theme != nil {
		r.Theme = o.Theme
	}
	if o.Pacing != nil {
		r.Pacing = o.Pacing
	}
	if o.StartPos != nil || o.StartTitle != "" || o.StartHeading != nil {
		r.StartPos, r.StartTitle, r.StartHeading = o.StartPos, o.StartTitle, o.StartHeading
	}
	r.Keys = mergeMaps(base.Keys, o.Keys)
	r.Blocks = mergeMaps(base.Blocks, o.Blocks)
	return r
}

// mergeMaps copies base and puts over's entries on it; nil when both are empty.
func mergeMaps[V any](base, over map[string]V) map[string]V {
	if len(base) == 0 && len(over) == 0 {
		return nil
	}
	m := maps.Clone(base)
	if m == nil {
		m = map[string]V{}
	}
	maps.Copy(m, over)
	return m
}
