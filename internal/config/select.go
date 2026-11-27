package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Presets are the layouts that need no file entry.
func Presets() []string {
	o, _ := find("preset")
	return o.enum
}

// UseLayout makes name the layout: a preset, or a layout saved under that
// name. A preset name wins, so that :w -n never saves a name that cannot be
// reached.
func (c Config) UseLayout(name string) (Config, error) {
	if slices.Contains(Presets(), name) {
		c.Preset, c.Layout = name, ""
		return c, nil
	}
	l, ok := c.SavedLayout(name)
	if !ok {
		return c, fmt.Errorf("layout: %q is not one of %s, or a saved layout (%s)",
			name, strings.Join(Presets(), ", "), c.savedNames(layoutsGroup))
	}
	c.Preset, c.Arrange, c.Layout = l.Preset, l.Arrange, name
	return c, nil
}

// UseTheme makes the colors saved under name the colors.
func (c Config) UseTheme(name string) (Config, error) {
	var t Colors
	var ok bool
	if c.Named != nil {
		t, ok = c.Named.Themes[name]
	}
	if !ok {
		return c, fmt.Errorf("theme: %q is not a saved theme (%s)", name, c.savedNames(themesGroup))
	}
	c.Colors, c.Theme = t, name
	return c, nil
}

// SavedLayout is the layout saved under name.
func (c Config) SavedLayout(name string) (Layout, bool) {
	if c.Named == nil {
		return Layout{}, false
	}
	l, ok := c.Named.Layouts[name]
	return l, ok
}

func (c Config) savedNames(group string) string {
	var names []string
	if c.Named != nil && group == layoutsGroup {
		names = slices.Sorted(maps.Keys(c.Named.Layouts))
	} else if c.Named != nil {
		names = slices.Sorted(maps.Keys(c.Named.Themes))
	}
	if len(names) == 0 {
		hint := ":w -l -n name"
		if group == themesGroup {
			hint = ":w -c -n name"
		}
		return "none saved; " + hint + " saves one"
	}
	return strings.Join(names, ", ")
}

// selectNamed applies the layout and theme the file names, once the whole
// file is read, so the order of the keys does not matter. The theme goes
// last because a color set by name beats colors given one by one.
func selectNamed(text []byte, cfg Config) (Config, error) {
	root, err := scanObject(text)
	if err != nil {
		return cfg, err
	}
	at := func(key string, err error) error {
		line := 1
		if _, _, m := locate(root, []string{key}); m != nil {
			line = lineAt(text, m.valStart)
		}
		return &Error{Line: line, Key: key, Msg: strings.TrimPrefix(err.Error(), key+": ")}
	}
	if cfg.Layout != "" {
		if cfg, err = cfg.UseLayout(cfg.Layout); err != nil {
			return cfg, at("layout", err)
		}
	}
	if cfg.Theme != "" {
		if cfg, err = cfg.UseTheme(cfg.Theme); err != nil {
			return cfg, at("theme", err)
		}
	}
	return cfg, nil
}
