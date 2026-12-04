package block

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// syntax is what the highlighter knows of a language.
type syntax struct {
	keywords  map[string]bool
	line      string // starts a comment to the end of the line
	blockOpen string // block comment, which may run over lines
	blockEnd  string
	quotes    string   // strings that end with the line
	multi     []string // strings that may run over lines
	fold      bool     // keywords in any case
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var c99 = "if else for while do switch case default break continue return goto struct union enum typedef static const void int char long short float double unsigned signed sizeof extern volatile inline NULL true false"

var syntaxes = map[string]syntax{
	"go": {keywords: words("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var nil true false"),
		line: "//", blockOpen: "/*", blockEnd: "*/", quotes: `"'`, multi: []string{"`"}},
	"python": {keywords: words("and as assert async await break class continue def del elif else except finally for from global if import in is lambda None nonlocal not or pass raise return try while with yield True False"),
		line: "#", quotes: `"'`, multi: []string{`"""`, `'''`}},
	"js": {keywords: words("async await break case catch class const continue default delete do else export extends finally for from function if import in instanceof let new null of return static super switch this throw try typeof undefined var void while yield true false interface type enum implements"),
		line: "//", blockOpen: "/*", blockEnd: "*/", quotes: `"'`, multi: []string{"`"}},
	"sh": {keywords: words("if then else elif fi for while until do done case esac in function select return exit export local readonly set unset true false"),
		line: "#", quotes: `"'`},
	"json": {keywords: words("true false null"), quotes: `"`},
	"yaml": {keywords: words("true false null yes no"), line: "#", quotes: `"'`},
	"c":    {keywords: words(c99), line: "//", blockOpen: "/*", blockEnd: "*/", quotes: `"'`},
	"cpp": {keywords: words(c99 + " class public private protected virtual namespace template typename using new delete this nullptr bool auto constexpr operator"),
		line: "//", blockOpen: "/*", blockEnd: "*/", quotes: `"'`},
	"rust": {keywords: words("as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while"),
		line: "//", blockOpen: "/*", blockEnd: "*/", quotes: `"`},
	"java": {keywords: words("abstract boolean break byte case catch char class const continue default do double else enum extends final finally float for if implements import instanceof int interface long new null package private protected public return short static super switch this throw throws try void volatile while true false"),
		line: "//", blockOpen: "/*", blockEnd: "*/", quotes: `"'`},
	"sql": {keywords: words("select from where and or not insert into values update set delete create table drop alter join left right inner outer on group by order having limit as in is null distinct union primary key foreign references index"),
		line: "--", blockOpen: "/*", blockEnd: "*/", quotes: `'"`, fold: true},
}

var aliases = map[string]string{
	"golang": "go", "py": "python", "python3": "python",
	"javascript": "js", "jsx": "js", "ts": "js", "tsx": "js", "typescript": "js", "mjs": "js",
	"bash": "sh", "shell": "sh", "zsh": "sh", "console": "sh",
	"yml": "yaml", "h": "c", "c++": "cpp", "cc": "cpp", "hpp": "cpp", "rs": "rust",
}

// Highlight splits code into lines of classed spans. A language it does not
// know is left plain: a guess would color it wrongly. CRLF line ends and tabs
// are normalized so every line is what the screen shows.
func Highlight(raw, lang string) []Line {
	lang = strings.ToLower(lang)
	if a, ok := aliases[lang]; ok {
		lang = a
	}
	syn, known := syntaxes[lang]
	src := strings.Split(strings.ReplaceAll(strings.TrimRight(raw, "\r\n"), "\t", "    "), "\n")
	out := make([]Line, len(src))
	open := "" // the delimiter that ends the comment or string running over lines
	for i, text := range src {
		text = strings.TrimSuffix(text, "\r")
		if !known {
			out[i] = Line{{text, Plain}}
			continue
		}
		out[i], open = syn.line1(text, open)
	}
	return out
}

// line1 highlights one line, given the delimiter still open from the lines
// before, and returns the one still open after it.
func (s syntax) line1(text, open string) (Line, string) {
	var out Line
	add := func(t string, c Class) {
		if n := len(out); n > 0 && out[n-1].Class == c {
			out[n-1].Text += t
		} else if t != "" {
			out = append(out, Span{t, c})
		}
	}
	// ends adds text up to and including delim, or all of it, and says whether delim was found.
	ends := func(rest, delim string, c Class, escapes bool) (string, bool) {
		for i := 0; i < len(rest); i++ {
			if escapes && rest[i] == '\\' && i+1 < len(rest) {
				i++
				continue
			}
			if strings.HasPrefix(rest[i:], delim) {
				add(rest[:i+len(delim)], c)
				return rest[i+len(delim):], true
			}
		}
		add(rest, c)
		return "", false
	}
	rest := text
	if open != "" {
		c, esc := String, open != s.blockEnd
		if !esc {
			c = Comment
		}
		var closed bool
		rest, closed = ends(rest, open, c, esc && open != "`")
		if !closed {
			return out, open
		}
		open = ""
	}
	prevWord := false
	for len(rest) > 0 {
		r := rune(rest[0])
		switch {
		case s.line != "" && strings.HasPrefix(rest, s.line):
			add(rest, Comment)
			return out, ""
		case s.blockOpen != "" && strings.HasPrefix(rest, s.blockOpen):
			add(s.blockOpen, Comment)
			var closed bool
			rest, closed = ends(rest[len(s.blockOpen):], s.blockEnd, Comment, false)
			if !closed {
				return out, s.blockEnd
			}
			prevWord = false
			continue
		}
		matched := false
		for _, m := range s.multi {
			if strings.HasPrefix(rest, m) {
				add(m, String)
				var closed bool
				rest, closed = ends(rest[len(m):], m, String, m != "`")
				if !closed {
					return out, m
				}
				matched, prevWord = true, false
				break
			}
		}
		if matched {
			continue
		}
		switch {
		case strings.ContainsRune(s.quotes, r):
			add(rest[:1], String)
			rest, _ = ends(rest[1:], rest[:1], String, true)
			prevWord = false
		case unicode.IsDigit(r) && !prevWord:
			n := 1
			for n < len(rest) && (rest[n] == '_' || rest[n] == '.' || isAlnum(rest[n])) {
				n++
			}
			add(rest[:n], Number)
			rest = rest[n:]
		case isAlpha(rest[0]):
			n := 1
			for n < len(rest) && (rest[n] == '_' || isAlnum(rest[n])) {
				n++
			}
			word := rest[:n]
			if s.fold {
				word = strings.ToLower(word)
			}
			if s.keywords[word] {
				add(rest[:n], Keyword)
			} else {
				add(rest[:n], Plain)
			}
			rest, prevWord = rest[n:], true
			continue
		default:
			_, size := utf8.DecodeRuneInString(rest)
			add(rest[:size], Plain)
			rest = rest[size:]
		}
		prevWord = false
	}
	return out, ""
}

func isAlpha(b byte) bool { return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func isAlnum(b byte) bool { return isAlpha(b) || b >= '0' && b <= '9' }

// Code draws highlighted lines in the window with a line-number gutter. A long
// line wraps onto continuation rows, and Row is the first display row shown.
// With NoWrap, as in the reading panes, it is cut instead and Col scrolls it.
func Code(lines []Line, v View) ([]Line, Max) {
	digits := len(strconv.Itoa(len(lines)))
	gutter := digits + 3
	room := max(v.Width-gutter, 0)
	if v.NoWrap {
		return codeCut(lines, v, digits, room)
	}

	var rows []Line
	for i, l := range lines {
		num := strconv.Itoa(i + 1)
		first := Span{strings.Repeat(" ", digits-len(num)) + num + " " + v.vbar() + " ", Dim}
		if v.Width < gutter {
			rows = append(rows, clip(Line{first}, 0, v.Width, v.marker()))
			continue
		}
		blank := Span{strings.Repeat(" ", digits+1) + v.vbar() + " ", Dim}
		for j, row := range wrapCode(l, room) {
			if j == 0 {
				rows = append(rows, append(Line{first}, row...))
			} else {
				rows = append(rows, append(Line{blank}, row...))
			}
		}
	}
	limit := Max{Row: max(len(rows)-v.Height, 0)}
	top := min(max(v.Row, 0), limit.Row)
	return rows[top:min(top+v.Height, len(rows))], limit
}

func codeCut(lines []Line, v View, digits, room int) ([]Line, Max) {
	gutter := digits + 3
	widest := 0
	for _, l := range lines {
		widest = max(widest, width(l))
	}
	limit := Max{Row: max(len(lines)-v.Height, 0), Col: max(widest-room, 0)}
	row, col := min(max(v.Row, 0), limit.Row), min(max(v.Col, 0), limit.Col)

	var out []Line
	for i := row; i < len(lines) && len(out) < v.Height; i++ {
		num := strconv.Itoa(i + 1)
		prefix := Span{strings.Repeat(" ", digits-len(num)) + num + " " + v.vbar() + " ", Dim}
		if v.Width < gutter {
			out = append(out, clip(Line{prefix}, 0, v.Width, v.marker()))
			continue
		}
		out = append(out, append(Line{prefix}, clip(lines[i], col, room, v.marker())...))
	}
	return out, limit
}

// breakAfter are the characters a row may end after, as in neovim's breakat.
const breakAfter = " !@*-+;:,./?"

// wrapCode splits a line into rows of at most room cells, as neovim does with
// linebreak and breakindent: at the last break character that fits, with the
// indent repeated, and mid-word only for a word that does not fit alone.
// Spaces at a break are dropped when they would start a row.
func wrapCode(l Line, room int) []Line {
	if room <= 0 {
		return []Line{nil}
	}
	cs := cells(l)
	indent := 0
	for indent < len(cs) && cs[indent].text == " " {
		indent++
	}
	if indent > room-2 { // room is left for a wide character
		indent = 0
	}
	var rows []Line
	for start, avail := 0, room; ; avail = room - indent {
		used, end, brk, text := 0, start, -1, false
		for end < len(cs) && used+cs[end].w <= avail {
			used += cs[end].w
			end++
			text = text || cs[end-1].text != " "
			if text && strings.Contains(breakAfter, cs[end-1].text) {
				brk = end
			}
		}
		cut := end
		switch {
		case end == len(cs):
		case text && cs[end].text == " ":
		case brk > start:
			cut = brk
		case end == start: // a character wider than the room: a blank takes its place
			cs[start] = cell{" ", Plain, 1}
			continue
		}
		row := Line{}
		if len(rows) > 0 && indent > 0 {
			row = Line{{strings.Repeat(" ", indent), Plain}}
		}
		for _, c := range cs[start:cut] {
			if n := len(row); n > 0 && row[n-1].Class == c.class {
				row[n-1].Text += c.text
			} else {
				row = append(row, Span{c.text, c.class})
			}
		}
		rows = append(rows, row)
		start = cut
		if start == len(cs) {
			return rows
		}
		for start < len(cs) && cs[start].text == " " {
			start++
		}
		if start == len(cs) {
			return rows
		}
	}
}
