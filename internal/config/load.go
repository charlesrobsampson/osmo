package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
)

// groupEntry says what each entry of a group is, for the error when the group
// is not an object.
func groupEntry(group string) string {
	if group == colorsGroup {
		return "color role"
	}
	if group == replyGroup {
		return "reply setting"
	}
	if group == labelsGroup {
		return "label setting"
	}
	return "block kind"
}

// Error is a problem in the config file, said the way an editor wants it:
// file:line: key: message. Key is empty for a problem that is not in one key.
type Error struct {
	File string
	Line int
	Key  string
	Msg  string
}

func (e *Error) Error() string {
	where := fmt.Sprintf("%s:%d", e.File, e.Line)
	if e.Key == "" {
		return where + ": " + e.Msg
	}
	return where + ": " + e.Key + ": " + e.Msg
}

// Load reads the file at path over the defaults: a key that is not there keeps
// its default, and a missing file is the defaults. It stops at the first
// problem and returns an *Error for it.
func Load(path string) (Config, error) {
	src, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg, err := Parse(src)
	var e *Error
	if errors.As(err, &e) {
		e.File = path
	}
	return cfg, err
}

// Parse is Load on text already in memory. Errors have no File.
func Parse(src []byte) (Config, error) {
	text, err := Strip(src)
	if err != nil {
		return Config{}, err
	}
	cfg := Default()
	dec := json.NewDecoder(bytes.NewReader(text))
	tok, err := dec.Token()
	switch {
	case err == io.EOF:
		return cfg, nil
	case err != nil:
		return Config{}, syntaxError(text, err, "")
	case tok != json.Delim('{'):
		return Config{}, &Error{Line: lineAt(text, int(dec.InputOffset())), Msg: "want an object holding the settings"}
	}
	if err := readObject(dec, text, "", &cfg); err != nil {
		return Config{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Config{}, &Error{Line: lineAt(text, int(dec.InputOffset())), Msg: "unexpected text after the closing brace"}
	}
	return selectNamed(text, cfg)
}

func readObject(dec *json.Decoder, text []byte, prefix string, cfg *Config) error {
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return syntaxError(text, err, prefix)
		}
		name, ok := tok.(string)
		if !ok {
			return &Error{Line: lineAt(text, int(dec.InputOffset())), Key: prefix, Msg: "want a key"}
		}
		key := prefix + name
		line := lineAt(text, int(dec.InputOffset()))
		if seen[key] {
			return &Error{Line: line, Key: key, Msg: "key given twice"}
		}
		seen[key] = true
		if key == keysGroup {
			if err := readKeys(dec, text, line, cfg); err != nil {
				return err
			}
			continue
		}
		if key == followGroup {
			if err := readFollow(dec, text, line, cfg); err != nil {
				return err
			}
			continue
		}
		if key == adaptersGroup {
			if err := readAdapters(dec, text, line, cfg); err != nil {
				return err
			}
			continue
		}
		if key == agentGroup {
			if err := readAgent(dec, text, line, cfg); err != nil {
				return err
			}
			continue
		}
		if key == arrangeKey {
			a, err := readArrange(dec, text, key, line)
			if err != nil {
				return err
			}
			cfg.Arrange = a
			continue
		}
		if key == layoutsGroup || key == themesGroup {
			if err := readNamed(dec, text, key, line, cfg); err != nil {
				return err
			}
			continue
		}
		if key == blocksGroup || key == colorsGroup || key == replyGroup || key == labelsGroup {
			if open, err := dec.Token(); err != nil {
				return syntaxError(text, err, key)
			} else if open != json.Delim('{') {
				return &Error{Line: line, Key: key, Msg: "want an object with one entry per " + groupEntry(key)}
			}
			if err := readObject(dec, text, key+".", cfg); err != nil {
				return err
			}
			continue
		}
		i := slices.IndexFunc(options, func(o option) bool { return o.key == key })
		if i < 0 {
			return &Error{Line: line, Key: key, Msg: "unknown key"}
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return syntaxError(text, err, key)
		}
		if msg := options[i].set(cfg, raw); msg != "" {
			return &Error{Line: line, Key: key, Msg: msg}
		}
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return syntaxError(text, err, prefix)
	}
	return nil
}

// set stores raw in the option's field, or says what is wrong with it.
func (o option) set(cfg *Config, raw json.RawMessage) string {
	var n float64
	var store func()
	switch p := o.ptr(cfg).(type) {
	case *string:
		if json.Unmarshal(raw, p) != nil {
			if o.enum == nil {
				return "want text"
			}
			return "want text, one of " + strings.Join(o.enum, ", ")
		}
		if o.enum != nil && !slices.Contains(o.enum, *p) {
			return fmt.Sprintf("%q is not one of %s", *p, strings.Join(o.enum, ", "))
		}
		return ""
	case *int:
		if json.Unmarshal(raw, &n) != nil || n != math.Trunc(n) {
			return "want a whole number"
		}
		if n > math.MaxInt32 {
			return fmt.Sprintf("%v is too large: must be at most %d", n, math.MaxInt32)
		}
		store = func() { *p = int(n) }
	case *float64:
		if json.Unmarshal(raw, &n) != nil {
			return "want a number"
		}
		store = func() { *p = n }
	}
	switch {
	case n == -1 && o.min == 0 && strings.HasPrefix(o.key, colorsGroup+"."):
		return fmt.Sprintf("-1 is out of range: must be from 0 to %v (-1, the terminal's own color, is only for %s.word)", o.max, colorsGroup)
	case math.IsInf(o.max, 1) && n < o.min:
		return fmt.Sprintf("%v is too small: must be at least %v", n, o.min)
	case n < o.min || n > o.max:
		return fmt.Sprintf("%v is out of range: must be from %v to %v", n, o.min, o.max)
	}
	store()
	return ""
}

// syntaxError names the line of a JSON error; text is the stripped file.
func syntaxError(text []byte, err error, key string) error {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		at := int(se.Offset) - 1
		if se.Offset >= int64(len(text)) {
			at = len(text) // an error at the end belongs to the last line
		}
		return &Error{Line: lineAt(text, at), Key: strings.TrimSuffix(key, "."), Msg: se.Error()}
	}
	return &Error{Line: lineAt(text, len(text)), Key: strings.TrimSuffix(key, "."), Msg: "the file ends too soon"}
}
