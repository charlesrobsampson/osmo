package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The functions here change one key of a config file's text and leave every
// other byte alone, comments included. They expect text that already parsed.

// object is where a JSON object sits in the text and what it holds.
type object struct {
	open, close int
	members     []member
}

type member struct {
	name             string
	start            int // the opening quote of the name
	valStart, valEnd int
	obj              *object // the value, when it is an object
}

var errScan = errors.New("config text ends too soon")

type scanner struct {
	s   []byte
	i   int
	err error
}

// scanObject finds the members of the top-level object. text must have its
// comments blanked, as Strip leaves it.
func scanObject(text []byte) (*object, error) {
	sc := &scanner{s: text}
	sc.skipSpace()
	if sc.i >= len(sc.s) || sc.s[sc.i] != '{' {
		return nil, errors.New("config is not an object")
	}
	o := sc.object()
	return o, sc.err
}

func (sc *scanner) skipSpace() {
	for sc.i < len(sc.s) && strings.IndexByte(" \t\r\n", sc.s[sc.i]) >= 0 {
		sc.i++
	}
}

func (sc *scanner) object() *object {
	o := &object{open: sc.i}
	sc.i++
	for sc.err == nil {
		sc.skipSpace()
		switch {
		case sc.i >= len(sc.s):
			sc.err = errScan
		case sc.s[sc.i] == '}':
			o.close = sc.i
			sc.i++
			return o
		case sc.s[sc.i] == ',':
			sc.i++
		default:
			m := member{start: sc.i}
			m.name = sc.text()
			sc.skipSpace()
			if sc.i >= len(sc.s) || sc.s[sc.i] != ':' {
				sc.err = errScan
				break
			}
			sc.i++
			sc.skipSpace()
			m.valStart = sc.i
			m.obj = sc.value()
			m.valEnd = sc.i
			o.members = append(o.members, m)
		}
	}
	return o
}

// text reads the string at the cursor and returns what it says.
func (sc *scanner) text() string {
	start := sc.i
	if sc.i >= len(sc.s) || sc.s[sc.i] != '"' {
		sc.err = errScan
		return ""
	}
	for sc.i++; sc.i < len(sc.s) && sc.s[sc.i] != '"'; sc.i++ {
		if sc.s[sc.i] == '\\' {
			sc.i++
		}
	}
	if sc.i >= len(sc.s) {
		sc.err = errScan
		return ""
	}
	sc.i++
	var s string
	_ = json.Unmarshal(sc.s[start:sc.i], &s)
	return s
}

// value skips the value at the cursor and returns it when it is an object.
func (sc *scanner) value() *object {
	if sc.i >= len(sc.s) {
		sc.err = errScan
		return nil
	}
	switch sc.s[sc.i] {
	case '{':
		return sc.object()
	case '"':
		sc.text()
	case '[':
		for depth := 0; sc.err == nil; {
			if sc.i >= len(sc.s) {
				sc.err = errScan
				break
			}
			switch sc.s[sc.i] {
			case '"':
				sc.text()
				continue
			case '[':
				depth++
			case ']':
				depth--
			}
			sc.i++
			if depth == 0 {
				break
			}
		}
	default:
		for sc.i < len(sc.s) && strings.IndexByte(",}] \t\r\n", sc.s[sc.i]) < 0 {
			sc.i++
		}
	}
	return nil
}

// locate follows path from root. It returns the object the walk stopped in,
// how many names of path were found, and the member of the last one found. A
// nil object means the path runs through a value that is not an object.
func locate(root *object, path []string) (in *object, found int, m *member) {
	in = root
	for found < len(path) {
		i := slices.IndexFunc(in.members, func(c member) bool { return c.name == path[found] })
		if i < 0 {
			return in, found, m
		}
		m = &in.members[i]
		found++
		if found == len(path) {
			return in, found, m
		}
		if m.obj == nil {
			return nil, found, m
		}
		in = m.obj
	}
	return in, found, m
}

func splice(b []byte, start, end int, with string) []byte {
	return slices.Concat(b[:start], []byte(with), b[end:])
}

func lineIndent(b []byte, at int) string {
	start := bytes.LastIndexByte(b[:at], '\n') + 1
	end := start
	for end < len(b) && (b[end] == ' ' || b[end] == '\t') {
		end++
	}
	return string(b[start:end])
}

// lineEnd is where the line holding b[i] ends, past any comment that follows
// the code, or the place of the next token when that comes first.
func lineEnd(b []byte, i int) int {
	for i < len(b) {
		switch {
		case b[i] == '\n':
			return i
		case b[i] == '\r' && i+1 < len(b) && b[i+1] == '\n':
			return i
		case b[i] == ' ' || b[i] == '\t':
			i++
		case bytes.HasPrefix(b[i:], []byte("//")):
			if j := bytes.IndexByte(b[i:], '\n'); j >= 0 {
				i += j
			} else {
				i = len(b)
			}
		case bytes.HasPrefix(b[i:], []byte("/*")):
			j := bytes.Index(b[i+2:], []byte("*/"))
			if j < 0 {
				return len(b)
			}
			i += j + 4
		default:
			return i
		}
	}
	return len(b)
}

func nested(names []string, value, indent string) string {
	name, _ := json.Marshal(names[0])
	if len(names) == 1 {
		return fmt.Sprintf("%s: %s", name, value)
	}
	inner := indent + "  "
	return fmt.Sprintf("%s: {\n%s%s\n%s}", name, inner, nested(names[1:], value, inner), indent)
}

// setKey makes the key at path hold value, a JSON text. It replaces the
// value, or adds the key at the end of its object, creating the objects of
// path that are not there.
func setKey(src []byte, path []string, value string) ([]byte, error) {
	text, err := Strip(src)
	if err != nil {
		return nil, err
	}
	root, err := scanObject(text)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", strings.Join(path, "."), err)
	}
	in, found, m := locate(root, path)
	switch {
	case in == nil:
		return nil, fmt.Errorf("%s is not an object", strings.Join(path[:found], "."))
	case found == len(path):
		return splice(src, m.valStart, m.valEnd, value), nil
	}
	nl := "\n"
	if bytes.Contains(src, []byte("\r\n")) {
		nl = "\r\n"
	}
	closeIndent := lineIndent(src, in.open)
	indent := closeIndent + "  "
	if len(in.members) > 0 && bytes.IndexByte(src[in.open:in.members[0].start], '\n') >= 0 {
		indent = lineIndent(src, in.members[0].start)
	}
	add := nl + indent + nested(path[found:], value, indent)
	if len(in.members) == 0 {
		if len(bytes.TrimSpace(src[in.open+1:in.close])) == 0 {
			return splice(src, in.open+1, in.close, add+nl+closeIndent), nil
		}
		return splice(src, in.open+1, in.open+1, add), nil
	}
	last := in.members[len(in.members)-1]
	at := lineEnd(src, last.valEnd)
	if at >= in.close { // the closing brace is on this line
		add += nl + closeIndent
		at = in.close
	}
	return splice(splice(src, at, at, add), last.valEnd, last.valEnd, ","), nil
}

// removeKey takes the key at path out, with its comma. A key that is not there
// is not an error. A comment on its own lines stays.
func removeKey(src []byte, path []string) ([]byte, error) {
	text, err := Strip(src)
	if err != nil {
		return nil, err
	}
	root, err := scanObject(text)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", strings.Join(path, "."), err)
	}
	in, found, m := locate(root, path)
	if in == nil || found < len(path) {
		return src, nil
	}
	start, end := m.start, m.valEnd
	lineStart := bytes.LastIndexByte(src[:start], '\n') + 1
	own := len(bytes.TrimSpace(src[lineStart:start])) == 0
	if own {
		start = lineStart
	}
	after := end + len(text[end:]) - len(bytes.TrimLeft(text[end:], " \t"))
	idx := slices.IndexFunc(in.members, func(c member) bool { return c.start == m.start })
	comma := -1
	switch {
	case after < len(text) && text[after] == ',':
		end = after + 1
	case idx > 0:
		prev := in.members[idx-1]
		if c := bytes.IndexByte(text[prev.valEnd:m.start], ','); c >= 0 {
			comma = prev.valEnd + c
		}
	}
	if rest := src[end:]; own {
		if nl := bytes.IndexByte(rest, '\n'); nl >= 0 && len(bytes.TrimSpace(rest[:nl])) == 0 {
			end += nl + 1
		}
	}
	out := splice(src, start, end, "")
	if comma >= 0 {
		out = splice(out, comma, comma+1, "")
	}
	return out, nil
}
