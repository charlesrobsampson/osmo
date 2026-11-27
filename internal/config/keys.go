package config

import "encoding/json"

// keysGroup is the key of the object that holds the keymap settings.
const keysGroup = "keys"

// Keys is the keys section: a preset name and, for each action, the keys it has
// instead of the preset's. The names are checked by whoever builds the keymap,
// so this package needs no knowledge of them.
type Keys struct {
	Preset string
	Bind   map[string][]string
}

// KeyBindings is what to build the keymap from: the section's preset and bind,
// or home with no changes when the file has no section.
func (c Config) KeyBindings() (preset string, bind map[string][]string) {
	if c.Keys == nil {
		return "home", nil
	}
	return c.Keys.Preset, c.Keys.Bind
}

func readKeys(dec *json.Decoder, text []byte, line int, cfg *Config) error {
	if cfg.Keys != nil {
		return &Error{Line: line, Key: keysGroup, Msg: "key given twice"}
	}
	if open, err := dec.Token(); err != nil {
		return syntaxError(text, err, keysGroup)
	} else if open != json.Delim('{') {
		return &Error{Line: line, Key: keysGroup, Msg: "want an object with preset and bind"}
	}
	section := Keys{Preset: "home"}
	cfg.Keys = &section
	seen := map[string]bool{}
	for dec.More() {
		name, line, err := readName(dec, text, keysGroup)
		if err != nil {
			return err
		}
		key := keysGroup + "." + name
		if seen[name] {
			return &Error{Line: line, Key: key, Msg: "key given twice"}
		}
		seen[name] = true
		switch name {
		case "preset":
			var s string
			if err := dec.Decode(&s); err != nil {
				return &Error{Line: line, Key: key, Msg: "want text, the name of a preset"}
			}
			if s == "" {
				return &Error{Line: line, Key: key, Msg: "want a preset name"}
			}
			section.Preset = s
		case "bind":
			if section.Bind, err = readBind(dec, text, line); err != nil {
				return err
			}
		default:
			return &Error{Line: line, Key: key, Msg: "unknown key"}
		}
	}
	if _, err := dec.Token(); err != nil {
		return syntaxError(text, err, keysGroup)
	}
	return nil
}

func readBind(dec *json.Decoder, text []byte, line int) (map[string][]string, error) {
	const key = keysGroup + ".bind"
	if open, err := dec.Token(); err != nil {
		return nil, syntaxError(text, err, key)
	} else if open != json.Delim('{') {
		return nil, &Error{Line: line, Key: key, Msg: "want an object with one entry per action"}
	}
	bind := map[string][]string{}
	for dec.More() {
		action, line, err := readName(dec, text, key)
		if err != nil {
			return nil, err
		}
		if _, dup := bind[action]; dup {
			return nil, &Error{Line: line, Key: key + "." + action, Msg: "key given twice"}
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, syntaxError(text, err, key+"."+action)
		}
		var seqs []string
		if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &seqs) != nil {
			return nil, &Error{Line: line, Key: key + "." + action, Msg: "want a list of keys"}
		}
		bind[action] = seqs
	}
	if _, err := dec.Token(); err != nil {
		return nil, syntaxError(text, err, key)
	}
	return bind, nil
}

// readName reads an object's next key and the line it is on.
func readName(dec *json.Decoder, text []byte, prefix string) (name string, line int, err error) {
	tok, err := dec.Token()
	if err != nil {
		return "", 0, syntaxError(text, err, prefix+".")
	}
	name, ok := tok.(string)
	line = lineAt(text, int(dec.InputOffset()))
	if !ok {
		return "", 0, &Error{Line: line, Key: prefix, Msg: "want a key"}
	}
	return name, line, nil
}
