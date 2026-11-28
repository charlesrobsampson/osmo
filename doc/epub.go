package doc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

const (
	defaultEPUBUncompressed = 256 << 20
	defaultEPUBEntries      = 20000
)

// EPUBLimits bounds what a book may cost to read. A zero field means its default.
type EPUBLimits struct {
	MaxUncompressed int64 // total bytes the archive may unpack to; default 256 MiB
	MaxEntries      int   // files in the archive; default 20,000
}

// ErrProtected is matched by the error for a book whose content is encrypted, such
// as one with DRM. Font obfuscation does not count.
var ErrProtected = errors.New("book is protected")

// fontObfuscation are the algorithms of META-INF/encryption.xml that only scramble
// embedded fonts, which a reader does not need.
var fontObfuscation = map[string]bool{
	"http://www.idpf.org/2008/embedding": true,
	"http://ns.adobe.com/pdf/enc#RC":     true,
}

type epubBook struct {
	files  map[string]*zip.File
	budget int64 // bytes still allowed to be unpacked
}

var errBudget = &refusal{"the book unpacks to more than its size limit", ErrTooLarge}

func (b *epubBook) read(name string) ([]byte, error) {
	f, ok := b.files[name]
	if !ok {
		return nil, fmt.Errorf("%s: not in the book", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	// The declared size can lie, so the budget is enforced on what is read.
	data, err := io.ReadAll(io.LimitReader(rc, b.budget+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if int64(len(data)) > b.budget {
		return nil, errBudget
	}
	b.budget -= int64(len(data))
	return data, nil
}

func unsafeEntryName(name string) bool {
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) || (len(name) > 1 && name[1] == ':') {
		return true
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

type opfItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type opfPackage struct {
	Metadata struct {
		Titles   []string `xml:"title"`
		Creators []string `xml:"creator"`
	} `xml:"metadata"`
	Manifest struct {
		Items []opfItem `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		TOC      string `xml:"toc,attr"`
		Itemrefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type spineItem struct {
	path      string
	mediaType string
}

func isHTMLMedia(mediaType string) bool {
	return mediaType == "application/xhtml+xml" || mediaType == "text/html" || mediaType == "application/x-dtbook+xml"
}

// ParseEPUB reads an EPUB book of size bytes, using only the standard library.
// Chapters are read in spine order. Titles and nesting come from the table of
// contents (toc.ncx, else the nav document); without one the chapters' own
// headings give them, and without headings each spine item is a section titled by
// its <title> or file name. The top of the tree is level 1, nesting follows the
// table of contents down to level 6, and a chapter's own headings nest below its
// entry. A chapter the table of contents does not list is read in place under the
// entry before it.
//
// Paragraphs, list items, quotes and line breaks are text; emphasis and other
// inline markup is dropped. Tables, pre-formatted code and images are blocks. An
// image block's source is epub: followed by the image's path in the book, for
// ExtractEPUBImage; no image is unpacked here. A part of the book that cannot be
// read (a missing file, bad markup, an image that is not there) is skipped and
// counted in Document.Note. Title and Author give the book's metadata.
//
// A book that unpacks past the limits, has an entry whose name would leave its
// folder, or is not a zip archive or EPUB is refused; one whose content is
// encrypted gives ErrProtected. Nothing is written to disk.
func ParseEPUB(r io.ReaderAt, size int64, lim EPUBLimits) (*Document, error) {
	if lim.MaxUncompressed <= 0 {
		lim.MaxUncompressed = defaultEPUBUncompressed
	}
	if lim.MaxEntries <= 0 {
		lim.MaxEntries = defaultEPUBEntries
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, &refusal{"unsupported file type (EPUB): not a zip archive", ErrUnsupported}
	}
	if len(zr.File) > lim.MaxEntries {
		return nil, &refusal{fmt.Sprintf("the book has more than %d files", lim.MaxEntries), ErrTooLarge}
	}
	book := &epubBook{files: make(map[string]*zip.File, len(zr.File)), budget: lim.MaxUncompressed}
	var declared uint64
	for _, f := range zr.File {
		if unsafeEntryName(f.Name) {
			return nil, &refusal{fmt.Sprintf("unsupported file type (EPUB): the archive has an entry named %q, which would leave its folder", f.Name), ErrUnsupported}
		}
		declared += f.UncompressedSize64
		if declared > uint64(lim.MaxUncompressed) {
			return nil, errBudget
		}
		book.files[f.Name] = f
	}

	if _, present := book.files["META-INF/encryption.xml"]; present {
		// Unreadable or broken, it cannot be shown to hold only fonts, so it refuses.
		protected := &refusal{"this book is DRM-protected and cannot be read", ErrProtected}
		data, err := book.read("META-INF/encryption.xml")
		if errors.Is(err, errBudget) {
			return nil, err
		}
		if err != nil {
			return nil, protected
		}
		dec := newXMLDecoder(bytes.NewReader(data))
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, protected
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "EncryptionMethod" && !fontObfuscation[attr(se, "Algorithm")] {
				return nil, protected
			}
		}
	}

	container, err := book.read("META-INF/container.xml")
	if errors.Is(err, errBudget) {
		return nil, err
	}
	if err != nil {
		return nil, &refusal{"unsupported file type (EPUB): no META-INF/container.xml", ErrUnsupported}
	}
	var rootfile string
	for dec := newXMLDecoder(bytes.NewReader(container)); ; {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "rootfile" && rootfile == "" {
			rootfile = attr(se, "full-path")
		}
	}
	opfPath, ok := resolveHref("", rootfile)
	if !ok {
		return nil, &refusal{"unsupported file type (EPUB): container.xml names no package file", ErrUnsupported}
	}
	opfData, err := book.read(opfPath)
	if errors.Is(err, errBudget) {
		return nil, err
	}
	if err != nil {
		return nil, &refusal{"unsupported file type (EPUB): the package file is missing", ErrUnsupported}
	}
	var pkg opfPackage
	if err := newXMLDecoder(bytes.NewReader(opfData)).Decode(&pkg); err != nil {
		return nil, &refusal{"unsupported file type (EPUB): the package file is not readable: " + err.Error(), ErrUnsupported}
	}
	opfDir := path.Dir(opfPath)

	byID := make(map[string]opfItem, len(pkg.Manifest.Items))
	for _, it := range pkg.Manifest.Items {
		byID[it.ID] = it
	}
	skipped := 0
	var spine []spineItem
	inSpine := map[string]bool{}
	for _, ref := range pkg.Spine.Itemrefs {
		it, ok := byID[ref.IDRef]
		p, resolved := resolveHref(opfDir, it.Href)
		if !ok || !resolved {
			skipped++
			continue
		}
		spine = append(spine, spineItem{p, it.MediaType})
		inSpine[p] = true
	}

	chapters := make([]chapter, len(spine))
	readable := make([]bool, len(spine))
	for i, it := range spine {
		if !isHTMLMedia(it.mediaType) {
			if !strings.HasPrefix(it.mediaType, "image/") {
				skipped++
			}
			continue
		}
		data, err := book.read(it.path)
		if errors.Is(err, errBudget) {
			return nil, err
		}
		if err != nil {
			skipped++
			continue
		}
		chapters[i] = parseChapter(data, path.Dir(it.path), func(p string) bool { _, ok := book.files[p]; return ok })
		readable[i] = true
		skipped += chapters[i].skipped
		if chapters[i].partial {
			skipped++
		}
	}

	toc, tocSkipped, err := book.tableOfContents(pkg, byID, opfDir, inSpine)
	if err != nil {
		return nil, err
	}
	skipped += tocSkipped

	d := &Document{}
	if len(pkg.Metadata.Titles) > 0 {
		d.title = strings.Join(strings.Fields(pkg.Metadata.Titles[0]), " ")
	}
	var authors []string
	for _, c := range pkg.Metadata.Creators {
		if c = strings.Join(strings.Fields(c), " "); c != "" {
			authors = append(authors, c)
		}
	}
	d.author = strings.Join(authors, ", ")

	assemble(d, spine, chapters, toc)
	if skipped > 0 {
		unit := "parts of the book"
		if skipped == 1 {
			unit = "part of the book"
		}
		d.note = fmt.Sprintf("%d %s could not be read", skipped, unit)
	}
	return d, nil
}

// tableOfContents finds the first usable table of contents: toc.ncx, then the nav
// document. It returns the entries that point into the spine and how many did not.
func (b *epubBook) tableOfContents(pkg opfPackage, byID map[string]opfItem, opfDir string, inSpine map[string]bool) (entries []tocEntry, skipped int, err error) {
	try := func(it opfItem, parse func([]byte, string) []tocEntry) error {
		p, ok := resolveHref(opfDir, it.Href)
		if !ok || len(entries) > 0 {
			return nil
		}
		data, err := b.read(p)
		if errors.Is(err, errBudget) {
			return err
		}
		if err != nil {
			return nil
		}
		var usable []tocEntry
		skipped = 0
		for _, e := range parse(data, path.Dir(p)) {
			if e.title == "" {
				continue
			}
			if inSpine[e.path] {
				usable = append(usable, e)
			} else {
				skipped++
			}
		}
		entries = usable
		return nil
	}
	var ncx, nav []opfItem
	for _, it := range pkg.Manifest.Items {
		switch {
		case it.MediaType == "application/x-dtbncx+xml" || (pkg.Spine.TOC != "" && it.ID == pkg.Spine.TOC):
			ncx = append(ncx, it)
		case strings.Contains(" "+it.Properties+" ", " nav ") || strings.EqualFold(path.Base(it.Href), "nav.xhtml") || strings.EqualFold(path.Base(it.Href), "toc.xhtml"):
			nav = append(nav, it)
		}
	}
	for _, it := range ncx {
		if err := try(it, parseNCX); err != nil {
			return nil, 0, err
		}
	}
	for _, it := range nav {
		if err := try(it, parseNav); err != nil {
			return nil, 0, err
		}
	}
	if len(entries) == 0 {
		skipped = 0
	}
	return entries, skipped, nil
}

// rankBelow is how many different h-numbers in used lie strictly between from and
// to, so nested headings go one level deeper for each used step and never skip.
func rankBelow(used map[int]bool, from, to int) int {
	n := 0
	for h := from + 1; h < to; h++ {
		if used[h] {
			n++
		}
	}
	return n
}

func fileTitle(p string) string {
	return strings.TrimSuffix(path.Base(p), path.Ext(p))
}

// assemble puts the spine's chapters together under the table of contents, or, with
// none, under the chapters' own headings, or one section for each spine item.
func assemble(d *Document, spine []spineItem, chapters []chapter, toc []tocEntry) {
	if len(toc) > 0 {
		assembleWithTOC(d, spine, chapters, toc)
		return
	}
	minLevel := MaxHeadingLevel + 1
	used := map[int]bool{}
	for _, ch := range chapters {
		for _, it := range ch.items {
			if it.kind == itemHeading {
				minLevel = min(minLevel, it.level)
				used[it.level] = true
			}
		}
	}
	byHeadings := minLevel <= MaxHeadingLevel
	for i, sp := range spine {
		ch := chapters[i]
		if !byHeadings && (isHTMLMedia(sp.mediaType) || strings.HasPrefix(sp.mediaType, "image/")) {
			d.addHeading(1, firstOf(ch.title, fileTitle(sp.path)))
		}
		if strings.HasPrefix(sp.mediaType, "image/") {
			bl := imageBlock(fileTitle(sp.path), sp.path)
			bl.Pos = len(d.words)
			d.blocks = append(d.blocks, bl)
			continue
		}
		for _, it := range ch.items {
			switch it.kind {
			case itemParagraph:
				d.addParagraph(it.text)
			case itemHeading:
				d.addHeading(min(1+rankBelow(used, minLevel-1, it.level), MaxHeadingLevel), it.text)
			case itemBlock:
				it.block.Pos = len(d.words)
				d.blocks = append(d.blocks, it.block)
			}
		}
	}
}

func assembleWithTOC(d *Document, spine []spineItem, chapters []chapter, toc []tocEntry) {
	byFile := map[string][]*tocEntry{}
	for i := range toc {
		byFile[toc[i].path] = append(byFile[toc[i].path], &toc[i])
	}
	var (
		level     int    // of the latest table of contents heading
		lastTitle string // of the latest one, to tell it from a heading that repeats it
		tocEnd    int    // word position right after that heading
		anchor    int    // the h-number the next nested heading is measured from
	)
	for i, sp := range spine {
		if strings.HasPrefix(sp.mediaType, "image/") {
			bl := imageBlock(fileTitle(sp.path), sp.path)
			bl.Pos = len(d.words)
			d.blocks = append(d.blocks, bl)
			continue
		}
		ch := chapters[i]
		minN := MaxHeadingLevel + 1
		used := map[int]bool{}
		ids := map[string]bool{}
		for _, it := range ch.items {
			if it.kind == itemHeading {
				minN = min(minN, it.level)
				used[it.level] = true
			}
			for _, id := range it.ids {
				ids[id] = true
			}
		}
		for _, id := range ch.tailIDs {
			ids[id] = true
		}
		done := map[*tocEntry]bool{}
		emit := func(e *tocEntry) {
			done[e] = true
			level, lastTitle = e.level, e.title
			d.addHeading(e.level, e.title)
			tocEnd = len(d.words)
			anchor = minN - 1
		}
		entries := byFile[sp.path]
		// An entry whose element is not in the file is placed at the file's start.
		for _, e := range entries {
			if e.frag == "" || !ids[e.frag] {
				emit(e)
			}
		}
		emitAt := func(at []string) {
			for _, id := range at {
				for _, e := range entries {
					if !done[e] && e.frag == id {
						emit(e)
					}
				}
			}
		}
		for _, it := range ch.items {
			emitAt(it.ids)
			switch it.kind {
			case itemParagraph:
				d.addParagraph(it.text)
			case itemBlock:
				it.block.Pos = len(d.words)
				d.blocks = append(d.blocks, it.block)
			case itemHeading:
				if len(d.words) == tocEnd && lastTitle != "" && strings.EqualFold(it.text, lastTitle) {
					anchor, lastTitle = it.level, ""
					continue
				}
				d.addHeading(min(level+1+rankBelow(used, anchor, it.level), MaxHeadingLevel), it.text)
			}
		}
		emitAt(ch.tailIDs)
	}
}

// EPUBImageSource is the prefix of the source of an image block read from a book.
const EPUBImageSource = "epub:"

// ExtractEPUBImage copies the image that src names, the source of an image block
// of the book in r (epub: and the percent-encoded path in the archive), to w. An
// image over maxBytes is refused with ErrTooLarge and a missing one is an error;
// w may hold part of an image after an error. The book is not unpacked anywhere
// else, and the caller chooses where w goes: a name in the archive is never a
// file name.
func ExtractEPUBImage(r io.ReaderAt, size int64, src string, w io.Writer, maxBytes int64) error {
	name, ok := strings.CutPrefix(src, EPUBImageSource)
	if !ok {
		return fmt.Errorf("extract image %s: not an image of a book", src)
	}
	name, ok = resolveHref("", name)
	if !ok {
		return fmt.Errorf("extract image %s: not a place in the book", src)
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("extract image %s: %w", src, err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		if f.UncompressedSize64 > uint64(maxBytes) {
			return &refusal{fmt.Sprintf("image %s is larger than %d MiB", name, maxBytes>>20), ErrTooLarge}
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("extract image %s: %w", name, err)
		}
		defer rc.Close()
		n, err := io.Copy(w, io.LimitReader(rc, maxBytes+1))
		switch {
		case err != nil:
			return fmt.Errorf("extract image %s: %w", name, err)
		case n > maxBytes:
			return &refusal{fmt.Sprintf("image %s is larger than %d MiB", name, maxBytes>>20), ErrTooLarge}
		}
		return nil
	}
	return fmt.Errorf("extract image %s: not in the book", name)
}
