package doc

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
)

type chapterItemKind int

const (
	itemParagraph chapterItemKind = iota
	itemHeading
	itemBlock
)

// chapterItem is one paragraph, heading or block of a chapter, in reading order.
// ids are the element ids that were opened since the previous item: where a table
// of contents entry with a fragment points.
type chapterItem struct {
	kind  chapterItemKind
	text  string // paragraph or heading text
	level int    // 1 to 6, for a heading
	block Block
	ids   []string
}

type chapter struct {
	title   string // from <title>, for a book with no table of contents
	items   []chapterItem
	tailIDs []string
	skipped int  // images that could not be placed
	partial bool // the markup stopped making sense, so the rest was dropped
}

var blockElements = map[string]bool{
	"p": true, "div": true, "li": true, "blockquote": true, "dd": true, "dt": true,
	"ul": true, "ol": true, "dl": true, "section": true, "article": true, "aside": true,
	"header": true, "footer": true, "nav": true, "main": true, "figure": true,
	"figcaption": true, "body": true, "hr": true, "address": true, "details": true,
	"summary": true, "tr": true, "caption": true, "center": true,
}

// maxEPUBRestarts bounds the work on a chapter that is nothing but mistakes.
const maxEPUBRestarts = 100

var skippedElements = map[string]bool{"head": true, "script": true, "style": true, "svg": true, "noscript": true}

// codeParents are the elements a <code> sits directly in when it is a block of its own.
var codeParents = map[string]bool{"body": true, "div": true, "section": true, "article": true, "blockquote": true, "figure": true}

var softHyphen = strings.NewReplacer("­", "", "​", "")

// charsetReader reads the encodings a book's XHTML declares that the standard
// library does not decode itself.
func charsetReader(label string, in io.Reader) (io.Reader, error) {
	switch strings.ToLower(label) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return in, nil
	case "iso-8859-1", "latin1", "windows-1252", "cp1252":
		raw, err := io.ReadAll(in)
		if err != nil {
			return nil, err
		}
		runes := make([]rune, len(raw))
		for i, b := range raw {
			runes[i] = rune(b)
		}
		return strings.NewReader(string(runes)), nil
	}
	return nil, errors.New("unsupported encoding " + label)
}

// newXMLDecoder reads package, navigation and container files, which are XML:
// void-tag guessing would break their <meta>text</meta> elements.
func newXMLDecoder(r io.Reader) *xml.Decoder {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = charsetReader
	return dec
}

// newChapterDecoder also closes HTML void tags (<br>, <meta>, <img>) left open.
func newChapterDecoder(r io.Reader) *xml.Decoder {
	dec := newXMLDecoder(r)
	dec.AutoClose = xml.HTMLAutoClose
	return dec
}

func attr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// resolveHref turns a reference found in the file at dir (a folder in the
// archive) into an archive path. ok is false for a remote reference and for one
// that climbs out of the archive.
func resolveHref(dir, href string) (string, bool) {
	href, _, _ = strings.Cut(href, "#")
	href, _, _ = strings.Cut(href, "?")
	if href == "" {
		return "", false
	}
	if u, err := url.Parse(href); err == nil && u.Scheme != "" {
		return "", false
	}
	if unescaped, err := url.PathUnescape(href); err == nil {
		href = unescaped
	}
	p := path.Join(dir, href)
	if p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
		return "", false
	}
	return p, true
}

func imageBlock(alt, archivePath string) Block {
	alt = strings.Join(strings.Fields(strings.NewReplacer("[", " ", "]", " ").Replace(alt)), " ")
	src := (&url.URL{Path: archivePath}).EscapedPath()
	return Block{Kind: BlockImage, Raw: "![" + alt + "](" + EPUBImageSource + src + ")"}
}

// tableRaw writes rows the way Markdown source writes a table.
func tableRaw(rows [][]string) string {
	var lines []string
	for i, row := range rows {
		cells := make([]string, len(row))
		for j, c := range row {
			cells[j] = strings.ReplaceAll(c, "|", `\|`)
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if i == 0 {
			lines = append(lines, "|"+strings.Repeat(" --- |", len(row)))
		}
	}
	return strings.Join(lines, "\n")
}

// parseChapter reads one XHTML or HTML file at dir. has says whether an archive
// path exists, so an image that is not there is counted instead of shown.
func parseChapter(data []byte, dir string, has func(string) bool) chapter {
	var (
		ch        chapter
		cur       strings.Builder // paragraph or heading text
		pending   []string
		stack     []string
		skipDepth int
		inTitle   bool
		heading   int // level of the open heading, 0 for none
		preDepth  int
		preText   strings.Builder
		preLang   string
		tableDeep int
		rows      [][]string
		row       []string
		cell      strings.Builder
		inCell    bool
	)
	take := func() []string { ids := pending; pending = nil; return ids }
	flush := func() {
		text := strings.Join(strings.Fields(softHyphen.Replace(cur.String())), " ")
		cur.Reset()
		if text != "" {
			ch.items = append(ch.items, chapterItem{kind: itemParagraph, text: text, ids: take()})
		}
	}
	addBlock := func(b Block) {
		ch.items = append(ch.items, chapterItem{kind: itemBlock, block: b, ids: take()})
	}
	addImage := func(src, alt string) {
		p, ok := resolveHref(dir, src)
		if !ok || !has(p) {
			ch.skipped++
			return
		}
		addBlock(imageBlock(alt, p))
	}
	out := func() *strings.Builder {
		if inCell {
			return &cell
		}
		return &cur
	}

	// The decoder gives up for good at some mistakes, such as an end tag with
	// nothing open, so reading starts again after the bad tag inside a stand-in
	// html and body, which also absorb the next stray end tags.
	const standIn = "<html><body>"
	base, prefix, restarts := 0, "", 0
	dec := newChapterDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			consumed := int(dec.InputOffset()) - len(prefix)
			restarts++
			if consumed <= 0 || base+consumed >= len(data) || restarts > maxEPUBRestarts {
				ch.partial = true
				break
			}
			flush()
			ch.skipped++
			base, prefix = base+consumed, standIn
			stack, skipDepth, heading, preDepth, tableDeep, inCell = nil, 0, 0, 0, 0, false
			dec = newChapterDecoder(io.MultiReader(strings.NewReader(prefix), bytes.NewReader(data[base:])))
			continue
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			stack = append(stack, name)
			if skipDepth > 0 {
				skipDepth++
				inTitle = inTitle || (name == "title" && slices.Contains(stack, "head"))
				if name == "image" {
					addImage(firstOf(attr(t, "href"), attr(t, "src")), "")
				}
				continue
			}
			if skippedElements[name] {
				skipDepth = 1
				continue
			}
			if id := attr(t, "id"); id != "" {
				// Open blocks first, so the id belongs to what this element holds.
				if blockElements[name] && heading == 0 && tableDeep == 0 && preDepth == 0 {
					flush()
				}
				pending = append(pending, id)
			}
			switch {
			case preDepth > 0:
				preDepth++
				if preLang == "" {
					preLang = codeLanguage(t)
				}
			case name == "pre" || (name == "code" && tableDeep == 0 && heading == 0 && len(stack) > 1 && codeParents[stack[len(stack)-2]]):
				flush()
				preDepth, preLang = 1, codeLanguage(t)
				preText.Reset()
			case name == "table":
				if tableDeep == 0 {
					flush()
					rows, row = nil, nil
				}
				tableDeep++
			case tableDeep == 1 && name == "tr":
				row = nil
			case tableDeep == 1 && (name == "td" || name == "th"):
				inCell = true
				cell.Reset()
			case name == "img":
				if tableDeep == 0 && heading == 0 {
					flush()
				}
				addImage(attr(t, "src"), attr(t, "alt"))
			case len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6':
				if tableDeep == 0 {
					flush()
					heading = int(name[1] - '0')
				}
			case name == "title":
				inTitle = true
			case name == "br":
				out().WriteByte(' ')
			case blockElements[name] && heading == 0 && tableDeep == 0:
				flush()
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if skipDepth > 0 {
				skipDepth--
				inTitle = inTitle && name != "title"
				continue
			}
			switch {
			case preDepth > 0:
				preDepth--
				if preDepth == 0 {
					addBlock(Block{Kind: BlockCode, Lang: preLang, Raw: strings.Trim(preText.String(), "\r\n")})
				}
			case name == "table" && tableDeep > 0:
				tableDeep--
				if tableDeep == 0 {
					if len(rows) > 0 {
						addBlock(Block{Kind: BlockTable, Raw: tableRaw(rows)})
					}
				}
			case tableDeep == 1 && (name == "td" || name == "th") && inCell:
				row = append(row, strings.Join(strings.Fields(softHyphen.Replace(cell.String())), " "))
				inCell = false
			case tableDeep == 1 && name == "tr":
				if len(row) > 0 {
					rows = append(rows, row)
				}
				row = nil
			case name == "title":
				inTitle = false
			case heading > 0 && len(name) == 2 && name[0] == 'h' && int(name[1]-'0') == heading:
				text := strings.Join(strings.Fields(softHyphen.Replace(cur.String())), " ")
				cur.Reset()
				if text != "" {
					ch.items = append(ch.items, chapterItem{kind: itemHeading, text: text, level: heading, ids: take()})
				}
				heading = 0
			case blockElements[name] && heading == 0 && tableDeep == 0:
				flush()
			}
		case xml.CharData:
			switch {
			case skipDepth > 0:
				if inTitle {
					ch.title += string(t)
				}
			case preDepth > 0:
				preText.Write(t)
			case inTitle:
				ch.title += string(t)
			default:
				if tableDeep > 0 && !inCell {
					continue
				}
				clean := strings.ToValidUTF8(string(t), "")
				if len(clean) != len(t) {
					ch.skipped++
				}
				out().WriteString(clean)
			}
		}
	}
	if preDepth > 0 {
		addBlock(Block{Kind: BlockCode, Lang: preLang, Raw: strings.Trim(preText.String(), "\r\n")})
	}
	flush()
	ch.title = strings.Join(strings.Fields(ch.title), " ")
	ch.tailIDs = take()
	return ch
}

func codeLanguage(se xml.StartElement) string {
	for _, c := range strings.Fields(attr(se, "class")) {
		if lang, ok := strings.CutPrefix(c, "language-"); ok {
			return lang
		}
	}
	return ""
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
