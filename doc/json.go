package doc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"encoding/json/jsontext"
)

// JSONError says where input stopped being JSON (or JSONC).
type JSONError struct {
	Line int // 1-based, in the input as given
	Err  error
}

func (e *JSONError) Error() string {
	return fmt.Sprintf("not valid JSON at line %d: %v", e.Line, e.Err)
}
func (e *JSONError) Unwrap() error { return e.Err }

// maxJSONDepth stops input that nests without end from using the stack.
const maxJSONDepth = 1000

// ParseJSON reads r to the end and builds a Document from the JSON in it, with
// // and /* */ comments and a comma before } or ] allowed (JSONC).
//
// An object key is a heading, nested by depth: level 1 for a top-level key, down to
// 6. A key deeper than that is a level 6 heading titled with its path from the
// level 6 key (f › g › h), a sibling of it. The text under a key is `key: value`
// for a scalar, and `key: empty object`, `key: empty array` or `key: null`. An
// array of scalars is a list, one paragraph per item, under the array's key. Any
// other array gives a heading for each item, titled [n] (counting from 0) and
// followed by the item's string name, id or title field when it has one. Key order is
// kept, so it follows the file.
//
// A comment is a paragraph in its place: above a key or array item it starts that
// section's text, at the end of a line it comes after the value on that line, at
// the top of the file it comes before the first heading, and at the end of an
// object or array it is part of the text of that object or array, before the
// members, since a section's own text comes before its subsections.
//
// Input that is not JSON gives a *JSONError. Input is cleaned as in ParseText.
func ParseJSON(r io.Reader) (*Document, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	root, intro, tail, jerr := parseJSONTree(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if jerr != nil {
		return nil, jerr
	}
	b := &jsonBuilder{doc: &Document{}}
	b.text(intro)
	b.content(root, 0, nil)
	b.text(tail)
	return b.doc, nil
}

type jsonComment struct {
	start, end int
	text       string
	ownLine    bool // nothing but space before it on its line
}

// jsonNode is a value, with the key or index it sits under.
type jsonNode struct {
	key      string
	hasKey   bool
	index    int
	kind     byte // '{', '[', or 's' for a scalar
	isString bool
	text     string // a scalar as it reads
	start    int    // of the key, or of the value
	valStart int
	end      int
	kids     []*jsonNode
	before   []string // comments read before the value
	after    []string // comments read after it
}

// blankComments returns data with the comments and any comma before } or ]
// turned into spaces, so offsets and lines stay what they were, and the comments
// it found. unterminated is where a block comment was left open, or -1.
func blankComments(data []byte) (clean []byte, comments []jsonComment, unterminated int) {
	clean = bytes.Clone(data)
	lineHasCode, comma := false, -1
	for i := 0; i < len(data); {
		switch c := data[i]; {
		case c == '"':
			j := i + 1
			for j < len(data) && data[j] != '"' && data[j] != '\n' {
				if data[j] == '\\' {
					j++
				}
				j++
			}
			lineHasCode, comma = true, -1
			i = j + 1
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			end := bytes.IndexByte(data[i:], '\n')
			if end < 0 {
				end = len(data)
			} else {
				end += i
			}
			comments = append(comments, jsonComment{i, end, commentText(data[i+2 : end]), !lineHasCode})
			blank(clean[i:end])
			i = end
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			end := bytes.Index(data[i+2:], []byte("*/"))
			if end < 0 {
				return clean, comments, i
			}
			end += i + 4
			comments = append(comments, jsonComment{i, end, commentText(data[i+2 : end-2]), !lineHasCode})
			if bytes.IndexByte(data[i:end], '\n') >= 0 {
				lineHasCode = false
			}
			blank(clean[i:end])
			i = end
		case c == '\n':
			lineHasCode = false
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == ',':
			lineHasCode, comma = true, i
			i++
		default:
			if (c == '}' || c == ']') && comma >= 0 {
				clean[comma] = ' '
			}
			lineHasCode, comma = true, -1
			i++
		}
	}
	return clean, comments, -1
}

// blank overwrites b with spaces, keeping line breaks.
func blank(b []byte) {
	for i, c := range b {
		if c != '\n' {
			b[i] = ' '
		}
	}
}

func commentText(b []byte) string {
	return strings.Join(strings.Fields(strings.ToValidUTF8(string(b), "�")), " ")
}

// parseJSONTree reads data into a tree of values and puts each comment where it is
// read. intro and tail are the comments before and after the value.
func parseJSONTree(data []byte) (root *jsonNode, intro, tail []string, jerr *JSONError) {
	clean, comments, open := blankComments(data)
	lineAt := func(off int) int { return 1 + bytes.Count(clean[:min(off, len(clean))], []byte("\n")) }
	if open >= 0 {
		return nil, nil, nil, &JSONError{lineAt(open), errors.New("comment is not closed")}
	}
	p := &jsonParser{d: jsontext.NewDecoder(bytes.NewReader(clean), jsontext.AllowDuplicateNames(true))}
	root, err := p.value()
	if err == nil {
		var v jsontext.Value
		switch v, err = p.d.ReadValue(); {
		case err == io.EOF:
			err = nil
		case err == nil:
			err = errors.New("more than one value")
			off := int(p.d.InputOffset()) - len(v)
			p.errOffset = off
		}
	}
	if err != nil {
		off := p.errOffset
		var se *jsontext.SyntacticError
		if errors.As(err, &se) {
			off = int(se.ByteOffset)
		}
		return nil, nil, nil, &JSONError{lineAt(off), err}
	}

	rest := comments
	var before, inside []jsonComment
	before, rest = splitComments(rest, root.valStart)
	inside, rest = splitComments(rest, root.end)
	cm := commenter{clean: clean}
	cm.place(root, inside)
	return root, texts(before), texts(rest), nil
}

type jsonParser struct {
	d         *jsontext.Decoder
	depth     int
	errOffset int // where the last error not from jsontext is
}

func (p *jsonParser) value() (*jsonNode, error) {
	switch p.d.PeekKind() {
	case '{', '[':
		if p.depth >= maxJSONDepth {
			p.errOffset = int(p.d.InputOffset())
			return nil, errors.New("nested too deeply")
		}
		p.depth++
		defer func() { p.depth-- }()
		open, err := p.d.ReadToken()
		if err != nil {
			return nil, err
		}
		n := &jsonNode{kind: byte(open.Kind()), valStart: int(p.d.InputOffset()) - 1}
		n.start = n.valStart
		for k := p.d.PeekKind(); k != '}' && k != ']'; k = p.d.PeekKind() {
			kid := &jsonNode{index: len(n.kids)}
			if n.kind == '{' {
				name, err := p.d.ReadValue()
				if err != nil {
					return nil, err
				}
				kid.start, kid.hasKey = int(p.d.InputOffset())-len(name), true
				key, _ := jsontext.AppendUnquote(nil, name)
				kid.key = string(key)
			}
			value, err := p.value()
			if err != nil {
				return nil, err
			}
			value.key, value.hasKey, value.index = kid.key, kid.hasKey, kid.index
			if kid.hasKey {
				value.start = kid.start
			}
			n.kids = append(n.kids, value)
		}
		if _, err := p.d.ReadToken(); err != nil {
			return nil, err
		}
		n.end = int(p.d.InputOffset())
		return n, nil
	}
	v, err := p.d.ReadValue()
	if err != nil {
		return nil, err
	}
	end := int(p.d.InputOffset())
	n := &jsonNode{kind: 's', start: end - len(v), valStart: end - len(v), end: end, text: string(v)}
	if v.Kind() == '"' {
		s, _ := jsontext.AppendUnquote(nil, v)
		n.text, n.isString = string(s), true
	}
	return n, nil
}

// splitComments cuts cs, in order, at the first comment starting at or after off.
func splitComments(cs []jsonComment, off int) (head, tail []jsonComment) {
	i := 0
	for i < len(cs) && cs[i].start < off {
		i++
	}
	return cs[:i], cs[i:]
}

func texts(cs []jsonComment) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.text
	}
	return out
}

// commenter hangs comments on the nodes they are read with.
type commenter struct{ clean []byte }

// place gives each comment inside n, which is in order, to one of n's members or
// to n.
func (c commenter) place(n *jsonNode, cs []jsonComment) {
	var prev *jsonNode
	for _, kid := range n.kids {
		var gap, inside, key []jsonComment
		gap, cs = splitComments(cs, kid.start)
		c.gap(n, prev, kid, gap)
		inside, cs = splitComments(cs, kid.end)
		key, inside = splitComments(inside, kid.valStart)
		kid.before = append(kid.before, texts(key)...)
		if kid.kind != 's' {
			c.place(kid, inside)
		}
		prev = kid
	}
	c.gap(n, prev, nil, cs)
}

// gap places comments between the members prev and next of n, either of which can
// be missing. One on a line of its own is read with the member after it, and one at
// the end of a line with the member ending that line.
func (c commenter) gap(n, prev, next *jsonNode, cs []jsonComment) {
	for _, cm := range cs {
		target := n
		switch {
		case cm.ownLine && next != nil:
			target = next
			target.before = append(target.before, cm.text)
			continue
		case !cm.ownLine && prev != nil && c.lastCode(cm.start)+1 == prev.end:
			target = prev
		}
		target.after = append(target.after, cm.text)
	}
}

// lastCode is the offset of the last byte before off on its line that is not
// space or a comma, or -1.
func (c commenter) lastCode(off int) int {
	i := off - 1
	for i >= 0 && strings.IndexByte(" \t\r,", c.clean[i]) >= 0 {
		i--
	}
	if i >= 0 && c.clean[i] == '\n' {
		return -1
	}
	return i
}

type jsonBuilder struct{ doc *Document }

func (b *jsonBuilder) text(paragraphs []string) {
	for _, p := range paragraphs {
		b.doc.addParagraph(p)
	}
}

// entry is a key or an array item: a heading and then what it holds. depth is the
// number of keys and items above it, itself included; trail is the titles from
// the level 6 ancestor down, once there is one.
func (b *jsonBuilder) entry(n *jsonNode, depth int, trail []string) {
	title := n.key
	if !n.hasKey {
		title = fmt.Sprintf("[%d]", n.index)
		for _, field := range []string{"name", "id", "title"} {
			if name := itemName(n, field); name != "" {
				title += " " + name
				break
			}
		}
	} else if len(strings.Fields(title)) == 0 {
		title = `""`
	}
	if depth >= 6 {
		trail = append(trail[:len(trail):len(trail)], title)
		title = strings.Join(trail, " › ")
	}
	b.doc.addHeading(min(depth, 6), title)
	b.text(n.before)
	b.content(n, depth, trail)
}

// itemName is the text of n's member called field when it is a string.
func itemName(n *jsonNode, field string) string {
	for _, kid := range n.kids {
		if kid.hasKey && kid.key == field && kid.isString {
			return strings.Join(strings.Fields(kid.text), " ")
		}
	}
	return ""
}

// content is what n reads as under its heading: its value, then the comments
// that go with it, then its members.
func (b *jsonBuilder) content(n *jsonNode, depth int, trail []string) {
	prefix := ""
	if n.hasKey {
		prefix = n.key + ": "
	}
	switch {
	case n.kind == 's':
		b.doc.addParagraph(prefix + n.text)
		b.text(n.after)
	case len(n.kids) == 0:
		empty := "empty object"
		if n.kind == '[' {
			empty = "empty array"
		}
		b.doc.addParagraph(prefix + empty)
		b.text(n.after)
	case n.kind == '[' && allScalars(n.kids):
		for _, kid := range n.kids {
			b.text(kid.before)
			b.doc.addParagraph(kid.text)
			b.text(kid.after)
		}
		b.text(n.after)
	default:
		b.text(n.after)
		for _, kid := range n.kids {
			b.entry(kid, depth+1, trail)
		}
	}
}

func allScalars(nodes []*jsonNode) bool {
	for _, n := range nodes {
		if n.kind != 's' {
			return false
		}
	}
	return true
}
