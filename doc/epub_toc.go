package doc

import (
	"bytes"
	"encoding/xml"
	"strings"
)

// tocEntry is one line of a table of contents: a title, where it points and how
// deep it is nested (1 for the top).
type tocEntry struct {
	title string
	path  string // archive path of the file it points at
	frag  string // element id inside that file, or ""
	level int
}

func splitFragment(href string) (file, frag string) {
	file, frag, _ = strings.Cut(href, "#")
	return file, frag
}

// parseNCX reads the navMap of a toc.ncx at dir.
func parseNCX(data []byte, dir string) []tocEntry {
	var entries []tocEntry
	dec := newXMLDecoder(bytes.NewReader(data))
	depth, inNavMap, inLabel := 0, false, false
	var title strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return entries
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "navMap":
				inNavMap = true
			case "navPoint":
				if inNavMap {
					depth++
					title.Reset()
				}
			case "text":
				inLabel = inNavMap
			case "content":
				if !inNavMap || depth == 0 {
					continue
				}
				file, frag := splitFragment(attr(t, "src"))
				p, ok := resolveHref(dir, file)
				if !ok {
					continue
				}
				entries = append(entries, tocEntry{
					title: strings.Join(strings.Fields(title.String()), " "),
					path:  p, frag: frag, level: min(depth, MaxHeadingLevel),
				})
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "navMap":
				inNavMap = false
			case "navPoint":
				if inNavMap {
					depth--
				}
			case "text":
				inLabel = false
			}
		case xml.CharData:
			if inLabel {
				title.Write(t)
			}
		}
	}
}

// parseNav reads the table of contents of an EPUB 3 navigation document at dir:
// the nav element marked toc (or the first one), where each nested list is one
// level deeper.
func parseNav(data []byte, dir string) []tocEntry {
	var navs [][]tocEntry
	var entries []tocEntry
	dec := newXMLDecoder(bytes.NewReader(data))
	var (
		inNav, isTOC bool
		navDepth     int
		lists        int
		href         string
		title        strings.Builder
		inLink       bool
	)
	closeNav := func() {
		if isTOC {
			navs = append([][]tocEntry{entries}, navs...)
		} else {
			navs = append(navs, entries)
		}
		entries, inNav = nil, false
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			if inNav {
				closeNav()
			}
			if len(navs) == 0 {
				return nil
			}
			return navs[0]
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case name == "nav" && !inNav:
				inNav, navDepth, lists = true, 1, 0
				isTOC = strings.Contains(" "+attr(t, "type")+" ", " toc ")
				continue
			case !inNav:
				continue
			}
			navDepth++
			switch name {
			case "ol", "ul":
				lists++
			case "a":
				inLink, href = true, attr(t, "href")
				title.Reset()
			}
		case xml.EndElement:
			if !inNav {
				continue
			}
			navDepth--
			switch strings.ToLower(t.Name.Local) {
			case "ol", "ul":
				lists--
			case "a":
				inLink = false
				file, frag := splitFragment(href)
				if p, ok := resolveHref(dir, file); ok && lists > 0 {
					entries = append(entries, tocEntry{
						title: strings.Join(strings.Fields(title.String()), " "),
						path:  p, frag: frag, level: min(lists, MaxHeadingLevel),
					})
				}
			}
			if navDepth == 0 {
				closeNav()
			}
		case xml.CharData:
			if inLink {
				title.Write(t)
			}
		}
	}
}
