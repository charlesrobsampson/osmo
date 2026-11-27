package config

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	layoutsGroup = "layouts"
	themesGroup  = "themes"
)

// Panes are the optional panes a layout can show, in the order a file lists them.
var Panes = []string{"tree", "stats", "keys"}

// Layout is a preset and the panes shown with it. Panes nil means the
// preset's own panes; an empty list means none.
type Layout struct {
	Preset  string
	Panes   []string
	Arrange *Arrangement // nil means the preset as it is
}

// Named holds what a file saved under a name. Config.Named is nil when the
// file has neither section, which keeps Config comparable.
type Named struct {
	Layouts map[string]Layout
	Themes  map[string]Colors
}

var validName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func readNamed(dec *json.Decoder, text []byte, group string, line int, cfg *Config) error {
	if open, err := dec.Token(); err != nil {
		return syntaxError(text, err, group)
	} else if open != json.Delim('{') {
		return &Error{Line: line, Key: group, Msg: "want an object with one entry per name"}
	}
	if cfg.Named == nil {
		cfg.Named = &Named{}
	}
	seen := map[string]bool{}
	for dec.More() {
		name, line, err := readName(dec, text, group)
		if err != nil {
			return err
		}
		key := group + "." + name
		switch {
		case !validName.MatchString(name):
			return &Error{Line: line, Key: key, Msg: "a name is letters, digits, - and _"}
		case seen[name]:
			return &Error{Line: line, Key: key, Msg: "key given twice"}
		}
		seen[name] = true
		if open, err := dec.Token(); err != nil {
			return syntaxError(text, err, key)
		} else if open != json.Delim('{') {
			return &Error{Line: line, Key: key, Msg: "want an object"}
		}
		if group == layoutsGroup {
			l, err := readLayout(dec, text, key, line)
			if err != nil {
				return err
			}
			if cfg.Named.Layouts == nil {
				cfg.Named.Layouts = map[string]Layout{}
			}
			cfg.Named.Layouts[name] = l
		} else {
			c, err := readTheme(dec, text, key)
			if err != nil {
				return err
			}
			if cfg.Named.Themes == nil {
				cfg.Named.Themes = map[string]Colors{}
			}
			cfg.Named.Themes[name] = c
		}
	}
	if _, err := dec.Token(); err != nil {
		return syntaxError(text, err, group)
	}
	return nil
}

// readLayout reads the members of a layout; the opening brace is already read.
func readLayout(dec *json.Decoder, text []byte, key string, line int) (Layout, error) {
	var l Layout
	havePreset := false
	for dec.More() {
		name, line, err := readName(dec, text, key)
		if err != nil {
			return l, err
		}
		field := key + "." + name
		switch name {
		case "preset":
			havePreset = true
			var s string
			if err := dec.Decode(&s); err != nil {
				return l, &Error{Line: line, Key: field, Msg: "want text, the name of a preset"}
			}
			o, _ := find("preset")
			if !slices.Contains(o.enum, s) {
				return l, &Error{Line: line, Key: field, Msg: fmt.Sprintf("%q is not one of %s", s, strings.Join(o.enum, ", "))}
			}
			l.Preset = s
		case "panes":
			if err := dec.Decode(&l.Panes); err != nil {
				return l, &Error{Line: line, Key: field, Msg: "want a list of panes: " + strings.Join(Panes, ", ")}
			}
			if msg := paneProblem(l.Panes); msg != "" {
				return l, &Error{Line: line, Key: field, Msg: msg}
			}
		case arrangeKey:
			if l.Arrange, err = readArrange(dec, text, field, line); err != nil {
				return l, err
			}
		default:
			return l, &Error{Line: line, Key: field, Msg: "unknown key"}
		}
	}
	if _, err := dec.Token(); err != nil {
		return l, syntaxError(text, err, key)
	}
	if !havePreset {
		return l, &Error{Line: line, Key: key, Msg: "preset is missing"}
	}
	return l, nil
}

// readTheme reads the color roles of a theme; a role left out keeps its default.
func readTheme(dec *json.Decoder, text []byte, key string) (Colors, error) {
	scratch := Config{Colors: defaultColors()}
	for dec.More() {
		name, line, err := readName(dec, text, key)
		if err != nil {
			return Colors{}, err
		}
		field := key + "." + name
		i := slices.IndexFunc(colorOptions, func(o option) bool { return o.key == colorsGroup+"."+name })
		if i < 0 {
			return Colors{}, &Error{Line: line, Key: field, Msg: "unknown key"}
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return Colors{}, syntaxError(text, err, field)
		}
		if msg := colorOptions[i].set(&scratch, raw); msg != "" {
			return Colors{}, &Error{Line: line, Key: field, Msg: strings.ReplaceAll(msg, colorsGroup+".", "")}
		}
	}
	if _, err := dec.Token(); err != nil {
		return Colors{}, syntaxError(text, err, key)
	}
	return scratch.Colors, nil
}

// paneProblem says what is wrong with a list of panes, or "".
func paneProblem(panes []string) string {
	for i, p := range panes {
		switch {
		case !slices.Contains(Panes, p):
			return fmt.Sprintf("%q is not one of %s", p, strings.Join(Panes, ", "))
		case slices.Contains(panes[:i], p):
			return fmt.Sprintf("%q given twice", p)
		}
	}
	return ""
}
