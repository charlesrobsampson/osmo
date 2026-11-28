package config

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
)

// followGroup is the key of the object that holds the follow mode settings.
const followGroup = "follow"

// Follow is the follow section: the patterns that mark a turn that says nothing
// itself as one that probably needs a decision.
type Follow struct {
	Patterns []string
}

// defaultFollowPatterns are Go regular expressions, matched against the whole
// text of a turn. A final question mark and the usual ways an agent asks.
var defaultFollowPatterns = []string{
	`\?\s*$`,
	`(?i)\b(shall|should) i\b`,
	`(?i)\b(do|would) you (want|like|prefer)\b`,
	`(?i)\bwhich (one|option|of)\b`,
	`(?i)\blet me know\b`,
}

// FollowPatterns is the patterns to guess by: the file's, which may be none, or
// the defaults when the file has no follow patterns. They are checked when the
// file is loaded, so they compile.
func (c Config) FollowPatterns() []string {
	if c.Follow == nil || c.Follow.Patterns == nil {
		return slices.Clone(defaultFollowPatterns)
	}
	return slices.Clone(c.Follow.Patterns)
}

func readFollow(dec *json.Decoder, text []byte, line int, cfg *Config) error {
	if open, err := dec.Token(); err != nil {
		return syntaxError(text, err, followGroup)
	} else if open != json.Delim('{') {
		return &Error{Line: line, Key: followGroup, Msg: "want an object with patterns and show"}
	}
	section := Follow{}
	seen := map[string]bool{}
	for dec.More() {
		name, line, err := readName(dec, text, followGroup)
		if err != nil {
			return err
		}
		key := followGroup + "." + name
		if seen[name] {
			return &Error{Line: line, Key: key, Msg: "key given twice"}
		}
		seen[name] = true
		var raw json.RawMessage
		switch name {
		case "show":
			if err := dec.Decode(&raw); err != nil {
				return syntaxError(text, err, key)
			}
			o, _ := find(key)
			if msg := o.set(cfg, raw); msg != "" {
				return &Error{Line: line, Key: key, Msg: msg}
			}
			continue
		case "patterns":
		default:
			return &Error{Line: line, Key: key, Msg: "unknown key"}
		}
		if err := dec.Decode(&raw); err != nil {
			return syntaxError(text, err, key)
		}
		var patterns []string
		if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &patterns) != nil {
			return &Error{Line: line, Key: key, Msg: "want a list of regular expressions"}
		}
		for i, p := range patterns {
			if _, err := regexp.Compile(p); err != nil {
				return &Error{Line: line, Key: key, Msg: fmt.Sprintf("pattern %d: %v", i+1, err)}
			}
		}
		section.Patterns = append([]string{}, patterns...)
		cfg.Follow = &section
	}
	if _, err := dec.Token(); err != nil {
		return syntaxError(text, err, followGroup)
	}
	return nil
}
