package config

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/converse"
)

const (
	agentGroup    = "agent"
	profilesGroup = agentGroup + ".profiles"
)

// Agent is the agent section: the profiles osmo agent knows besides the built-in one.
type Agent struct {
	Profiles []converse.Profile
}

// AgentProfiles is the profiles the file describes, in its order, or none.
func (c Config) AgentProfiles() []converse.Profile {
	if c.Agent == nil {
		return nil
	}
	return slices.Clone(c.Agent.Profiles)
}

func readAgent(dec *json.Decoder, text []byte, line int, cfg *Config) error {
	if open, err := dec.Token(); err != nil {
		return syntaxError(text, err, agentGroup)
	} else if open != json.Delim('{') {
		return &Error{Line: line, Key: agentGroup, Msg: "want an object with profiles"}
	}
	if cfg.Agent != nil {
		return &Error{Line: line, Key: agentGroup, Msg: "key given twice"}
	}
	cfg.Agent = &Agent{}
	seen := false
	for dec.More() {
		name, line, err := readName(dec, text, agentGroup)
		if err != nil {
			return err
		}
		if name != "profiles" {
			return &Error{Line: line, Key: agentGroup + "." + name, Msg: "unknown key"}
		}
		if seen {
			return &Error{Line: line, Key: profilesGroup, Msg: "key given twice"}
		}
		seen = true
		if err := readProfiles(dec, text, line, cfg.Agent); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return syntaxError(text, err, agentGroup)
	}
	return nil
}

func readProfiles(dec *json.Decoder, text []byte, line int, agent *Agent) error {
	if open, err := dec.Token(); err != nil {
		return syntaxError(text, err, profilesGroup)
	} else if open != json.Delim('{') {
		return &Error{Line: line, Key: profilesGroup, Msg: "want an object with one entry per agent command"}
	}
	seen := map[string]bool{}
	for dec.More() {
		name, line, err := readName(dec, text, profilesGroup)
		if err != nil {
			return err
		}
		key := profilesGroup + "." + name
		switch {
		case !validName.MatchString(name):
			return &Error{Line: line, Key: key, Msg: "a name is letters, digits, - and _"}
		case seen[name]:
			return &Error{Line: line, Key: key, Msg: "key given twice"}
		}
		seen[name] = true
		p, err := readProfile(dec, text, name, line)
		if err != nil {
			return err
		}
		agent.Profiles = append(agent.Profiles, p)
	}
	if _, err := dec.Token(); err != nil {
		return syntaxError(text, err, profilesGroup)
	}
	return nil
}

func readProfile(dec *json.Decoder, text []byte, name string, line int) (converse.Profile, error) {
	key := profilesGroup + "." + name
	p := converse.Profile{Name: name}
	if open, err := dec.Token(); err != nil {
		return p, syntaxError(text, err, key)
	} else if open != json.Delim('{') {
		return p, &Error{Line: line, Key: key, Msg: "want an object with command and protocol"}
	}
	words := map[string]*[]string{"command": &p.Command, "resume": &p.Resume}
	strs := map[string]*string{"adapter": &p.Adapter, "transcripts": &p.Transcripts, "format": &p.Format}
	seen := map[string]bool{}
	for dec.More() {
		field, fieldLine, err := readName(dec, text, key)
		if err != nil {
			return p, err
		}
		fieldKey := key + "." + field
		if seen[field] {
			return p, &Error{Line: fieldLine, Key: fieldKey, Msg: "key given twice"}
		}
		seen[field] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return p, syntaxError(text, err, fieldKey)
		}
		switch {
		case words[field] != nil:
			if json.Unmarshal(raw, words[field]) != nil {
				return p, &Error{Line: fieldLine, Key: fieldKey, Msg: "want a list of words, one per argument"}
			}
		case strs[field] != nil:
			if json.Unmarshal(raw, strs[field]) != nil {
				return p, &Error{Line: fieldLine, Key: fieldKey, Msg: "want text"}
			}
		case field == "protocol":
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return p, &Error{Line: fieldLine, Key: fieldKey, Msg: "want text"}
			}
			p.Protocol = converse.Protocol(s)
		default:
			return p, &Error{Line: fieldLine, Key: fieldKey, Msg: "unknown key"}
		}
	}
	if _, err := dec.Token(); err != nil {
		return p, syntaxError(text, err, key)
	}
	if err := p.Validate(); err != nil {
		field, msg, _ := strings.Cut(err.Error(), ": ")
		return p, &Error{Line: line, Key: key + "." + field, Msg: msg}
	}
	return p, nil
}
