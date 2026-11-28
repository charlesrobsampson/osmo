package convo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Mapping describes a tool that writes one JSON object per line, by the dotted
// path ("message.role") of each field, so that a new tool needs no code.
type Mapping struct {
	Name string // the adapter's name, which --format takes

	Role string // required
	Text string // required: a string, or a list of strings and objects with a text field
	ID   string // optional; lines with the same role and id are one turn
	Tool string // optional: a line where this is a non-empty string is a tool call of that name, nested under the open turn

	// User and Agent are the values of Role that mean those roles. A line with
	// another role is skipped. With neither given, the role is used as written.
	User  []string
	Agent []string
}

var reservedFormats = []string{"auto", "text", "jsonl"}

// Validate says what is wrong with m, if anything.
func (m Mapping) Validate() error {
	switch {
	case m.Name == "" || strings.ContainsAny(m.Name, " \t=,"):
		return errors.New("the name is empty or has spaces, = or commas")
	case slices.Contains(reservedFormats, m.Name):
		return fmt.Errorf("the name %q is a format of its own", m.Name)
	case m.Role == "":
		return errors.New("role: the field holding the role is required")
	case m.Text == "":
		return errors.New("text: the field holding the text is required")
	}
	return nil
}

// NewMapping is the adapter for m. It fails when m is not valid.
func NewMapping(m Mapping) (Adapter, error) {
	if err := m.Validate(); err != nil {
		return Adapter{}, fmt.Errorf("mapping %s: %w", m.Name, err)
	}
	return Adapter{
		Name: m.Name,
		Detect: func(first string) bool {
			obj, ok := decodeObject([]byte(first))
			if !ok {
				return false
			}
			_, role := fieldAt(obj, m.Role)
			_, text := fieldAt(obj, m.Text)
			return role && text
		},
		Record: func(line []byte) (Record, error) {
			obj, ok := decodeObject(line)
			if !ok {
				return Record{}, &RecordError{"not a JSON object"}
			}
			rec := Record{}
			if m.ID != "" {
				v, _ := fieldAt(obj, m.ID)
				rec.ID = scalarText(v)
			}
			var parts []string
			v, _ := fieldAt(obj, m.Text)
			switch x := v.(type) {
			case string:
				parts = []string{x}
			case []any:
				for _, item := range x {
					switch it := item.(type) {
					case string:
						parts = append(parts, it)
					case map[string]any:
						if s, ok := it["text"].(string); ok {
							parts = append(parts, s)
						}
					}
				}
			}
			text := strings.TrimSpace(strings.Join(parts, "\n\n"))

			if m.Tool != "" {
				v, _ := fieldAt(obj, m.Tool)
				if name, _ := v.(string); name != "" {
					rec.Parts = []Part{{Kind: PartToolCall, Name: name, Text: text}}
					return rec, nil
				}
			}
			v, _ = fieldAt(obj, m.Role)
			role, _ := v.(string)
			switch {
			case slices.Contains(m.User, role):
				rec.Role = "user"
			case slices.Contains(m.Agent, role):
				rec.Role = "agent"
			case len(m.User) == 0 && len(m.Agent) == 0 && strings.TrimSpace(role) != "":
				rec.Role = strings.TrimSpace(role)
			default:
				return Record{}, ErrSkip
			}
			if text != "" {
				rec.Parts = []Part{{Kind: PartText, Text: text}}
			}
			return rec, nil
		},
	}, nil
}

func decodeObject(line []byte) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	var obj map[string]any
	if dec.Decode(&obj) != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

// fieldAt follows a dotted path through nested objects.
func fieldAt(obj map[string]any, path string) (any, bool) {
	var v any = obj
	for _, key := range strings.Split(path, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[key]; !ok {
			return nil, false
		}
	}
	return v, true
}

func scalarText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
