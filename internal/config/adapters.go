package config

import (
	"encoding/json"
	"slices"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

// adaptersGroup is the key of the object that describes other tools' transcripts,
// one entry per tool, as osmo --format takes them.
const adaptersGroup = "adapters"

// Adapters is the adapters section: other tools' transcripts, in the order of the file.
type Adapters struct {
	Mappings []convo.Mapping
}

// Mappings is the adapters the file describes, or none.
func (c Config) Mappings() []convo.Mapping {
	if c.Adapters == nil {
		return nil
	}
	return slices.Clone(c.Adapters.Mappings)
}

func readAdapters(dec *json.Decoder, text []byte, line int, cfg *Config) error {
	if open, err := dec.Token(); err != nil {
		return syntaxError(text, err, adaptersGroup)
	} else if open != json.Delim('{') {
		return &Error{Line: line, Key: adaptersGroup, Msg: "want an object with one entry per tool"}
	}
	if cfg.Adapters != nil {
		return &Error{Line: line, Key: adaptersGroup, Msg: "key given twice"}
	}
	cfg.Adapters = &Adapters{}
	seen := map[string]bool{}
	for dec.More() {
		name, line, err := readName(dec, text, adaptersGroup)
		if err != nil {
			return err
		}
		key := adaptersGroup + "." + name
		switch {
		case !validName.MatchString(name):
			return &Error{Line: line, Key: key, Msg: "a name is letters, digits, - and _"}
		case seen[name]:
			return &Error{Line: line, Key: key, Msg: "key given twice"}
		}
		seen[name] = true
		m, err := readMapping(dec, text, name, line)
		if err != nil {
			return err
		}
		cfg.Adapters.Mappings = append(cfg.Adapters.Mappings, m)
	}
	if _, err := dec.Token(); err != nil {
		return syntaxError(text, err, adaptersGroup)
	}
	return nil
}

func readMapping(dec *json.Decoder, text []byte, name string, line int) (convo.Mapping, error) {
	key := adaptersGroup + "." + name
	if open, err := dec.Token(); err != nil {
		return convo.Mapping{}, syntaxError(text, err, key)
	} else if open != json.Delim('{') {
		return convo.Mapping{}, &Error{Line: line, Key: key, Msg: "want an object with role and text"}
	}
	m := convo.Mapping{Name: name}
	paths := map[string]*string{"role": &m.Role, "text": &m.Text, "id": &m.ID, "tool": &m.Tool}
	values := map[string]*[]string{"user": &m.User, "agent": &m.Agent}
	seen := map[string]bool{}
	for dec.More() {
		field, fieldLine, err := readName(dec, text, key)
		if err != nil {
			return m, err
		}
		fieldKey := key + "." + field
		if seen[field] {
			return m, &Error{Line: fieldLine, Key: fieldKey, Msg: "key given twice"}
		}
		seen[field] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return m, syntaxError(text, err, fieldKey)
		}
		switch {
		case paths[field] != nil:
			if json.Unmarshal(raw, paths[field]) != nil {
				return m, &Error{Line: fieldLine, Key: fieldKey, Msg: "want text, the dotted path of a field"}
			}
		case values[field] != nil:
			if json.Unmarshal(raw, values[field]) != nil {
				return m, &Error{Line: fieldLine, Key: fieldKey, Msg: "want a list of the role values that mean this"}
			}
		default:
			return m, &Error{Line: fieldLine, Key: fieldKey, Msg: "unknown key"}
		}
	}
	if _, err := dec.Token(); err != nil {
		return m, syntaxError(text, err, key)
	}
	if err := m.Validate(); err != nil {
		return m, &Error{Line: line, Key: key, Msg: err.Error()}
	}
	return m, nil
}
