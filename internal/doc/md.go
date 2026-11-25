package doc

import (
	"io"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// diagramLangs are the fence languages shown as diagrams instead of code.
var diagramLangs = map[string]bool{"mermaid": true, "plantuml": true, "dot": true}

var mdParser = goldmark.New(goldmark.WithExtensions(extension.Table)).Parser()

// ParseMarkdown reads r to the end and builds a Document from the Markdown in it.
//
// Paragraphs, list items and headings give words (a heading's title is part of the
// word stream and is its own paragraph and sentence). Inline markup gives its text
// only: a link gives its label, a code span its text, raw HTML nothing. Tables,
// fenced and indented code, fenced diagrams and images are Blocks with no words.
// An image inside a paragraph ends that paragraph, so a block is never inside a run
// of words. A YAML front matter block at the very start is dropped. Input is cleaned
// as in ParseText.
func ParseMarkdown(r io.Reader) (*Document, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	s := strings.ToValidUTF8(string(raw), "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = stripFrontMatter(strings.TrimPrefix(s, "\xef\xbb\xbf"))

	src := []byte(s)
	root := mdParser.Parse(gtext.NewReader(src))
	b := &mdBuilder{doc: &Document{}, src: src}
	b.walk(root)
	return b.doc, nil
}

// stripFrontMatter removes a "---" ... "---" (or "...") block at the start of s.
// Without a closing line the text is returned unchanged.
func stripFrontMatter(s string) string {
	first, rest, ok := strings.Cut(s, "\n")
	if !ok || strings.TrimRight(first, " \t") != "---" {
		return s
	}
	for rest != "" {
		line, after, _ := strings.Cut(rest, "\n")
		switch strings.TrimRight(line, " \t") {
		case "---", "...":
			return after
		}
		rest = after
	}
	return s
}

type mdBuilder struct {
	doc   *Document
	src   []byte
	stack []int // indexes of the open headings, by increasing level

	cur     strings.Builder // text of the paragraph being built
	pending []Block         // images found inside a heading, emitted after it
	inHead  bool
}

func (b *mdBuilder) walk(n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Heading:
			b.heading(c)
		case *ast.Paragraph, *ast.TextBlock:
			b.inline(c)
			b.flush()
		case *ast.FencedCodeBlock:
			b.fenced(c)
		case *ast.CodeBlock:
			b.addBlock(Block{Kind: BlockCode, Raw: b.lines(c)})
		case *extast.Table:
			b.table(c)
		case *ast.HTMLBlock, *ast.ThematicBreak:
		default:
			b.walk(c)
		}
	}
}

func (b *mdBuilder) flush() {
	b.doc.addParagraph(b.cur.String())
	b.cur.Reset()
}

func (b *mdBuilder) addBlock(bl Block) {
	bl.Pos = len(b.doc.Words)
	b.doc.Blocks = append(b.doc.Blocks, bl)
}

func (b *mdBuilder) heading(h *ast.Heading) {
	b.inHead = true
	b.inline(h)
	b.inHead = false
	title := strings.Join(strings.Fields(b.cur.String()), " ")
	for len(b.stack) > 0 && b.doc.Headings[b.stack[len(b.stack)-1]].Level >= h.Level {
		b.stack = b.stack[:len(b.stack)-1]
	}
	parent := -1
	if len(b.stack) > 0 {
		parent = b.stack[len(b.stack)-1]
	}
	b.stack = append(b.stack, len(b.doc.Headings))
	b.doc.Headings = append(b.doc.Headings, Heading{
		Level: h.Level, Title: title, Pos: len(b.doc.Words), Parent: parent,
	})
	b.flush()
	for _, bl := range b.pending {
		b.addBlock(bl)
	}
	b.pending = b.pending[:0]
}

func (b *mdBuilder) fenced(f *ast.FencedCodeBlock) {
	var lang string
	if f.Info != nil {
		if fields := strings.Fields(string(f.Info.Value(b.src))); len(fields) > 0 {
			lang = fields[0]
		}
	}
	kind := BlockCode
	if diagramLangs[strings.ToLower(lang)] {
		kind, lang = BlockDiagram, strings.ToLower(lang)
	}
	b.addBlock(Block{Kind: kind, Lang: lang, Raw: b.lines(f)})
}

// lines joins the source lines of a code block's body.
func (b *mdBuilder) lines(n ast.Node) string {
	var sb strings.Builder
	ls := n.Lines()
	for i := 0; i < ls.Len(); i++ {
		seg := ls.At(i)
		sb.Write(seg.Value(b.src))
	}
	return sb.String()
}

// table returns the source lines from the header row to the last row. Each node
// knows where it starts, and the delimiter row has no node, so the end is the end
// of the last row's line (or of the delimiter line when there are no body rows).
func (b *mdBuilder) table(t *extast.Table) {
	// Not t.Pos(): a table that follows a paragraph line directly starts there.
	start := t.FirstChild().Pos()
	last := t.LastChild()
	end := b.lineEnd(last.Pos())
	if _, isHeader := last.(*extast.TableHeader); isHeader {
		end = b.lineEnd(end + 1)
	}
	// Inside a quote or list item each line carries the container's prefix; drop
	// as much of it as the header line had.
	lineStart := strings.LastIndexByte(string(b.src[:start]), '\n') + 1
	prefix := start - lineStart
	var rows []string
	for i, line := range strings.Split(string(b.src[start:end]), "\n") {
		if i > 0 {
			k := 0
			for k < prefix && k < len(line) && strings.IndexByte(" \t>", line[k]) >= 0 {
				k++
			}
			line = line[k:]
		}
		rows = append(rows, line)
	}
	b.addBlock(Block{Kind: BlockTable, Raw: strings.Join(rows, "\n")})
}

// lineEnd returns the offset of the newline ending the line that holds pos, or the
// end of the source.
func (b *mdBuilder) lineEnd(pos int) int {
	if pos >= len(b.src) {
		return len(b.src)
	}
	if i := strings.IndexByte(string(b.src[pos:]), '\n'); i >= 0 {
		return pos + i
	}
	return len(b.src)
}

// inline appends the text of n's inline children to b.cur. An image ends the
// paragraph so far and becomes a block (after the heading, inside a heading).
func (b *mdBuilder) inline(n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			b.cur.WriteString(unescape(b.src[c.Segment.Start:c.Segment.Stop]))
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.cur.WriteByte(' ')
			}
		case *ast.String:
			b.cur.Write(c.Value)
		case *ast.CodeSpan:
			b.codeSpan(c)
		case *ast.AutoLink:
			b.cur.Write(c.Label(b.src))
		case *ast.Image:
			bl := Block{Kind: BlockImage, Raw: b.imageSource(c)}
			if b.inHead {
				b.pending = append(b.pending, bl)
				continue
			}
			b.flush()
			b.addBlock(bl)
		case *ast.RawHTML:
			if c.Segments.Len() > 0 {
				seg := c.Segments.At(0)
				tag := strings.ToLower(string(b.src[seg.Start:seg.Stop]))
				if strings.HasPrefix(tag, "<br") {
					b.cur.WriteByte(' ')
				}
			}
		default: // emphasis, links, autolinks: their children are the text
			b.inline(c)
		}
	}
}

// codeSpan appends the text of a code span, which is taken literally.
func (b *mdBuilder) codeSpan(c *ast.CodeSpan) {
	for t := c.FirstChild(); t != nil; t = t.NextSibling() {
		if t, ok := t.(*ast.Text); ok {
			b.cur.Write(b.src[t.Segment.Start:t.Segment.Stop])
		}
	}
}

// imageSource writes an image back in the form ![alt](src "title").
func (b *mdBuilder) imageSource(img *ast.Image) string {
	var sb strings.Builder
	sb.WriteString("![")
	sb.WriteString(b.plain(img))
	sb.WriteString("](")
	dest := string(img.Destination)
	if strings.ContainsAny(dest, " \t") {
		dest = "<" + dest + ">"
	}
	sb.WriteString(dest)
	if len(img.Title) > 0 {
		sb.WriteString(` "` + strings.ReplaceAll(string(img.Title), `"`, `\"`) + `"`)
	}
	sb.WriteString(")")
	return sb.String()
}

// plain returns the text under n, with no markup.
func (b *mdBuilder) plain(n ast.Node) string {
	var sb strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			sb.WriteString(unescape(b.src[c.Segment.Start:c.Segment.Stop]))
			if c.SoftLineBreak() || c.HardLineBreak() {
				sb.WriteByte(' ')
			}
		default:
			sb.WriteString(b.plain(c))
		}
	}
	return sb.String()
}

// unescape resolves backslash escapes and character references in literal text.
func unescape(v []byte) string {
	var out []byte
	chunk := 0
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) && util.IsPunct(v[i+1]) {
			out = append(out, resolveRefs(v[chunk:i])...)
			out = append(out, v[i+1])
			i++
			chunk = i + 1
		}
	}
	out = append(out, resolveRefs(v[chunk:])...)
	return string(out)
}

func resolveRefs(v []byte) []byte {
	if !strings.Contains(string(v), "&") {
		return v
	}
	return util.ResolveNumericReferences(util.ResolveEntityNames(v))
}
