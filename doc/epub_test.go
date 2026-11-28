package doc_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
)

func parseBook(t *testing.T, data []byte) *doc.Document {
	t.Helper()
	d, err := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), doc.EPUBLimits{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

type headingRow struct {
	level  int
	title  string
	parent int
}

func headingRows(d *doc.Document) []headingRow {
	var rows []headingRow
	for _, h := range d.Headings() {
		rows = append(rows, headingRow{h.Level, h.Title, h.Parent})
	}
	return rows
}

func text(d *doc.Document) string {
	var words []string
	for _, w := range d.Words() {
		words = append(words, w.Text)
	}
	return strings.Join(words, " ")
}

func TestEPUBTreeFollowsTheTableOfContents(t *testing.T) {
	wantTree := []headingRow{
		{1, "One", -1},
		{2, "Part A", 0},
		{3, "Detail", 1},
		{1, "Two", -1},
	}
	for _, toc := range []string{"ncx", "nav", "both"} {
		t.Run(toc, func(t *testing.T) {
			d := parseBook(t, bookSpec{toc: toc, headings: true}.build(t))
			if got := headingRows(d); !slices.Equal(got, wantTree) {
				t.Errorf("headings\n got %v\nwant %v", got, wantTree)
			}
			if d.Title() != "Sample Book" || d.Author() != "Ann Author, Bob Writer" {
				t.Errorf("title %q author %q", d.Title(), d.Author())
			}
			if d.Note() != "" {
				t.Errorf("note %q", d.Note())
			}
		})
	}
}

func TestEPUBText(t *testing.T) {
	d := parseBook(t, bookSpec{toc: "ncx", headings: true}.build(t))
	want := "One Hello bright world again — fine. Second line here. item a item b quoted words " +
		"Part A Text of A1. Detail Deep words. Footnote text. Two Second chapter. Unlisted chapter words."
	if got := text(d); got != want {
		t.Errorf("text\n got %q\nwant %q", got, want)
	}
	if strings.Contains(text(d), "hidden") || strings.Contains(text(d), "color") || strings.Contains(text(d), "Cover Page") {
		t.Errorf("head, script or style text was read: %q", text(d))
	}
	for i, h := range d.Headings() {
		if w := d.WordText(h.Pos); w == "" {
			t.Errorf("heading %d has no word at %d", i, h.Pos)
		}
	}
	if one, _ := d.Heading(0); d.WordText(one.Pos) != "One" {
		t.Errorf("first heading is at %q", d.WordText(one.Pos))
	}
}

func TestEPUBUnlistedChapterReadsUnderThePreviousEntry(t *testing.T) {
	d := parseBook(t, bookSpec{toc: "ncx", headings: true}.build(t))
	two, _ := d.Heading(3)
	last := d.WordCount() - 1
	if d.WordText(last) != "words." || last < two.Pos {
		t.Fatalf("last word %q at %d, Two starts at %d", d.WordText(last), last, two.Pos)
	}
	if d.HeadingCount() != 4 {
		t.Errorf("the unlisted chapter made a heading: %v", headingRows(d))
	}
}

func TestEPUBBlocks(t *testing.T) {
	d := parseBook(t, bookSpec{toc: "ncx", headings: true}.build(t))
	type blockRow struct {
		kind doc.BlockKind
		lang string
		raw  string
		at   string // the word the block comes before
	}
	var got []blockRow
	for _, b := range d.Blocks() {
		got = append(got, blockRow{b.Kind, b.Lang, b.Raw, d.WordText(b.Pos)})
	}
	want := []blockRow{
		{doc.BlockImage, "", "![Cover](epub:OEBPS/img/cover.png)", "One"},
		{doc.BlockTable, "", "| Name | Qty |\n| --- | --- |\n| apple | 3 |", "Footnote"},
		{doc.BlockCode, "go", "x := 1\ny := 2", "Footnote"},
		{doc.BlockImage, "", "![A picture](epub:OEBPS/img/pic.png)", "Footnote"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("blocks\n got %q\nwant %q", got, want)
	}
}

func TestEPUBWithoutATableOfContents(t *testing.T) {
	tests := []struct {
		name string
		spec bookSpec
		want []headingRow
	}{
		{"chapter headings give the tree", bookSpec{toc: "none", headings: true}, []headingRow{
			{1, "One", -1}, {2, "Part A", 0}, {3, "Detail", 1}, {1, "Two", -1},
		}},
		{"a section for each spine item", bookSpec{toc: "none"}, []headingRow{
			{1, "Cover Page", -1}, {1, "Chapter One File", -1}, {1, "Chapter Two File", -1}, {1, "ch3", -1},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parseBook(t, tt.spec.build(t))
			if got := headingRows(d); !slices.Equal(got, tt.want) {
				t.Errorf("headings\n got %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestEPUBChapterHeadingsNestUnderTheEntryWithoutAFragment(t *testing.T) {
	// The table of contents points at whole files, so the h2 and h3 nest below.
	ncx := `<ncx><navMap>
 <navPoint><navLabel><text>One</text></navLabel><content src="ch1.xhtml"/></navPoint>
 <navPoint><navLabel><text>Two</text></navLabel><content src="ch2.xhtml"/></navPoint></navMap></ncx>`
	d := parseBook(t, bookSpec{toc: "ncx", headings: true, extra: []zipFile{{"OEBPS/toc.ncx", ncx}}}.build(t))
	want := []headingRow{{1, "One", -1}, {2, "Part A", 0}, {3, "Detail", 1}, {1, "Two", -1}}
	if got := headingRows(d); !slices.Equal(got, want) {
		t.Errorf("headings\n got %v\nwant %v", got, want)
	}
}

func TestEPUBNestingIsCappedAtSix(t *testing.T) {
	var points strings.Builder
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&points, `<navPoint><navLabel><text>L%d</text></navLabel><content src="ch1.xhtml#f%d"/>`, i, i)
	}
	points.WriteString(strings.Repeat("</navPoint>", 8))
	ncx := `<ncx><navMap>` + points.String() + `</navMap></ncx>`
	body := ""
	for i := 1; i <= 8; i++ {
		body += fmt.Sprintf(`<p id="f%d">para %d</p>`, i, i)
	}
	d := parseBook(t, bookSpec{toc: "ncx", extra: []zipFile{{"OEBPS/toc.ncx", ncx}, {"OEBPS/ch1.xhtml", xhtml("x", body)}}}.build(t))
	for i, h := range d.Headings() {
		if h.Level > doc.MaxHeadingLevel || h.Level < 1 || (h.Parent >= 0 && (h.Parent >= i)) {
			t.Errorf("heading %d: %+v", i, h)
		}
	}
	if d.HeadingCount() != 8 {
		t.Errorf("%d headings", d.HeadingCount())
	}
	if h, _ := d.Heading(7); h.Level != 6 {
		t.Errorf("level of the eighth %d", h.Level)
	}
}

func TestEPUBTableOfContentsEntriesInOneFileSplitIt(t *testing.T) {
	ncx := `<ncx><navMap>
 <navPoint><navLabel><text>First</text></navLabel><content src="ch1.xhtml#a"/></navPoint>
 <navPoint><navLabel><text>Second</text></navLabel><content src="ch1.xhtml#b"/></navPoint>
 <navPoint><navLabel><text>Lost</text></navLabel><content src="ch1.xhtml#nothere"/></navPoint></navMap></ncx>`
	body := `<p>before</p><div id="a"><p>alpha words</p></div><p id="b">beta words</p>`
	d := parseBook(t, bookSpec{toc: "ncx", extra: []zipFile{{"OEBPS/toc.ncx", ncx}, {"OEBPS/ch1.xhtml", xhtml("x", body)}}}.build(t))
	pos := map[string]int{}
	for _, h := range d.Headings() {
		pos[h.Title] = h.Pos
	}
	if d.WordText(pos["First"]+1) != "alpha" || d.WordText(pos["Second"]+1) != "beta" {
		t.Errorf("entries split at the wrong place: %v in %q", pos, text(d))
	}
	if pos["Lost"] >= pos["First"] {
		t.Errorf("an entry whose id is missing goes to the start of the file: %v", pos)
	}
}

func TestEPUBTableOfContentsThatPointsNowhereFallsBack(t *testing.T) {
	ncx := `<ncx><navMap><navPoint><navLabel><text>Gone</text></navLabel><content src="missing.xhtml"/></navPoint></navMap></ncx>`
	d := parseBook(t, bookSpec{toc: "ncx", headings: true, extra: []zipFile{{"OEBPS/toc.ncx", ncx}}}.build(t))
	if got := headingRows(d); len(got) != 4 || got[0].title != "One" {
		t.Errorf("headings %v", got)
	}
}

func TestEPUBEntitiesAndMarkupThatIsNotWellFormed(t *testing.T) {
	body := `<p>caf&eacute; &copy; &hellip; a&nbsp;b &lt;tag&gt; &unknownthing; tom &amp; jerry</p>
<p>unclosed <b>bold <i>both</p>
<p class=bare>no quotes<br>
broken line</p>
</div></span>
<p>tail`
	d := parseBook(t, bookSpec{toc: "none", extra: []zipFile{{"OEBPS/ch1.xhtml", xhtml("x", body)}}}.build(t))
	got := text(d)
	for _, want := range []string{"café © … a b <tag>", "tom & jerry", "unclosed bold both", "no quotes broken line", "tail"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q not in %q", want, got)
		}
	}
}

func TestEPUBLatin1Chapter(t *testing.T) {
	body := "<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><html><body><p>caf\xe9 au lait</p></body></html>"
	d := parseBook(t, bookSpec{toc: "none", extra: []zipFile{{"OEBPS/ch1.xhtml", body}}}.build(t))
	if !strings.Contains(text(d), "café au lait") {
		t.Errorf("text %q", text(d))
	}
}

func TestEPUBSkippedPartsAreCounted(t *testing.T) {
	tests := []struct {
		name string
		spec bookSpec
		note string
	}{
		{"nothing missing", bookSpec{toc: "ncx"}, ""},
		{"a spine item that is not in the manifest", bookSpec{toc: "ncx", extraSpec: "|<itemref idref=\"nope\"/>"}, "1 part of the book could not be read"},
		{"a chapter missing from the archive", bookSpec{toc: "ncx", extraSpec: "<item id=\"ghost\" href=\"ghost.xhtml\" media-type=\"application/xhtml+xml\"/>|<itemref idref=\"ghost\"/>"}, "1 part of the book could not be read"},
		{"a spine item that is not text", bookSpec{toc: "ncx", extraSpec: "<item id=\"font\" href=\"f.otf\" media-type=\"font/otf\"/>|<itemref idref=\"font\"/>", extra: []zipFile{{"OEBPS/f.otf", "x"}}}, "1 part of the book could not be read"},
		{"an image that is not there and a remote one", bookSpec{toc: "ncx", extra: []zipFile{
			{"OEBPS/ch2.xhtml", xhtml("x", `<p>t</p><img src="img/none.png"/><img src="http://example.com/a.png"/>`)}}}, "2 parts of the book could not be read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parseBook(t, tt.spec.build(t))
			if d.Note() != tt.note {
				t.Errorf("note %q, want %q", d.Note(), tt.note)
			}
			if d.WordCount() == 0 {
				t.Error("a skipped part stopped the reading")
			}
		})
	}
}

func TestEPUBImageSpineItemIsAnImageBlock(t *testing.T) {
	d := parseBook(t, bookSpec{toc: "ncx", extraSpec: "|<itemref idref=\"pic\"/>"}.build(t))
	n := d.BlockCount()
	b, _ := d.Block(n - 1)
	if b.Kind != doc.BlockImage || b.Pos != d.WordCount() || !strings.Contains(b.Raw, "epub:OEBPS/img/pic.png") {
		t.Errorf("last block %+v", b)
	}
}

func TestEPUBSVGCoverPage(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><title>hidden</title><text>hidden too</text><image xlink:href="img/cover.png"/></svg>`
	d := parseBook(t, bookSpec{toc: "none", extra: []zipFile{{"OEBPS/cover.xhtml", xhtml("Cover", svg)}}}.build(t))
	if b, _ := d.Block(0); b.Kind != doc.BlockImage || !strings.Contains(b.Raw, "img/cover.png") {
		t.Errorf("block %+v", b)
	}
	if strings.Contains(text(d), "hidden") {
		t.Errorf("svg text was read: %q", text(d))
	}
}

func TestEPUBWithoutMetadata(t *testing.T) {
	d := parseBook(t, bookSpec{toc: "ncx", noTitle: true}.build(t))
	if d.Title() != "" || d.Author() != "" {
		t.Errorf("title %q author %q", d.Title(), d.Author())
	}
}

func TestEPUBPackageHrefs(t *testing.T) {
	// A percent-encoded name, and a reference that climbs out of the archive.
	opf := `<package xmlns="http://www.idpf.org/2007/opf"><metadata/><manifest>
 <item id="a" href="my%20chapter.xhtml" media-type="application/xhtml+xml"/>
 <item id="b" href="../../outside.xhtml" media-type="application/xhtml+xml"/></manifest>
 <spine><itemref idref="a"/><itemref idref="b"/></spine></package>`
	data := zipOf(t, zipFile{"mimetype", mimetype}, zipFile{"META-INF/container.xml", container},
		zipFile{"OEBPS/content.opf", opf}, zipFile{"OEBPS/my chapter.xhtml", xhtml("x", "<p>spaced name</p>")})
	d := parseBook(t, data)
	if text(d) != "x spaced name" && !strings.Contains(text(d), "spaced name") {
		t.Errorf("text %q", text(d))
	}
	if d.Note() != "1 part of the book could not be read" {
		t.Errorf("note %q", d.Note())
	}
}

func TestEPUBSameParseEveryTime(t *testing.T) {
	data := bookSpec{toc: "both", headings: true}.build(t)
	a, b := parseBook(t, data), parseBook(t, data)
	if a.WordCount() != b.WordCount() || !slices.Equal(headingRows(a), headingRows(b)) {
		t.Error("two parses of the same book differ")
	}
}

func TestEPUBRefusals(t *testing.T) {
	enc := func(algorithm string) string {
		return `<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#"><enc:EncryptedData><enc:EncryptionMethod Algorithm="` + algorithm + `"/><enc:CipherData><enc:CipherReference URI="OEBPS/ch1.xhtml"/></enc:CipherData></enc:EncryptedData></encryption>`
	}
	many := bookSpec{toc: "ncx"}
	var padding []zipFile
	for i := 0; i < 60; i++ {
		padding = append(padding, zipFile{fmt.Sprintf("OEBPS/pad%d.txt", i), "x"})
	}
	many.extra = padding
	big := bookSpec{toc: "ncx", extra: []zipFile{{"OEBPS/big.bin", strings.Repeat("a", 1<<20)}}}
	tests := []struct {
		name    string
		data    []byte
		lim     doc.EPUBLimits
		is      error
		message string
	}{
		{"dot dot name", bookSpec{toc: "ncx", extra: []zipFile{{"../evil.txt", "x"}}}.build(t), doc.EPUBLimits{}, doc.ErrUnsupported, "leave its folder"},
		{"nested dot dot name", bookSpec{toc: "ncx", extra: []zipFile{{"OEBPS/../../evil.txt", "x"}}}.build(t), doc.EPUBLimits{}, doc.ErrUnsupported, "leave its folder"},
		{"absolute name", bookSpec{toc: "ncx", extra: []zipFile{{"/etc/passwd", "x"}}}.build(t), doc.EPUBLimits{}, doc.ErrUnsupported, "leave its folder"},
		{"backslash dot dot name", bookSpec{toc: "ncx", extra: []zipFile{{`..\evil.txt`, "x"}}}.build(t), doc.EPUBLimits{}, doc.ErrUnsupported, "leave its folder"},
		{"too many entries", many.build(t), doc.EPUBLimits{MaxEntries: 50}, doc.ErrTooLarge, "more than 50 files"},
		{"unpacks too large", big.build(t), doc.EPUBLimits{MaxUncompressed: 512 << 10}, doc.ErrTooLarge, "size limit"},
		{"drm", bookSpec{toc: "ncx", extra: []zipFile{{"META-INF/encryption.xml", enc("http://www.w3.org/2001/04/xmlenc#aes128-cbc")}}}.build(t), doc.EPUBLimits{}, doc.ErrProtected, "DRM-protected"},
		{"not a zip", []byte("words, not a zip"), doc.EPUBLimits{}, doc.ErrUnsupported, "not a zip archive"},
		{"no container", zipOf(t, zipFile{"mimetype", mimetype}), doc.EPUBLimits{}, doc.ErrUnsupported, "container.xml"},
		{"package missing", zipOf(t, zipFile{"mimetype", mimetype}, zipFile{"META-INF/container.xml", container}), doc.EPUBLimits{}, doc.ErrUnsupported, "package file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := doc.ParseEPUB(bytes.NewReader(tt.data), int64(len(tt.data)), tt.lim)
			if !errors.Is(err, tt.is) || err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Errorf("error %v, want %v containing %q", err, tt.is, tt.message)
			}
		})
	}
}

func TestEPUBFontObfuscationIsNotDRM(t *testing.T) {
	enc := `<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#"><enc:EncryptedData><enc:EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/><enc:CipherData><enc:CipherReference URI="OEBPS/f.otf"/></enc:CipherData></enc:EncryptedData></encryption>`
	parseBook(t, bookSpec{toc: "ncx", extra: []zipFile{{"META-INF/encryption.xml", enc}}}.build(t))
}

func TestEPUBLyingSizeStillStopsAtTheLimit(t *testing.T) {
	// A zip bomb: a chapter that is tiny compressed and huge unpacked.
	data := bookSpec{toc: "none", extra: []zipFile{{"OEBPS/ch3.xhtml", xhtml("x", "<p>"+strings.Repeat("a ", 3<<20)+"</p>")}}}.build(t)
	_, err := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), doc.EPUBLimits{MaxUncompressed: 1 << 20})
	if !errors.Is(err, doc.ErrTooLarge) {
		t.Errorf("error %v", err)
	}
}

func TestReadAndLoadEPUB(t *testing.T) {
	data := bookSpec{toc: "ncx", headings: true}.build(t)
	dir := t.TempDir()
	renamed := filepath.Join(dir, "book")
	named := filepath.Join(dir, "a.epub")
	for _, p := range []string{renamed, named} {
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := parseBook(t, data)
	for _, tt := range []struct {
		name string
		get  func() (*doc.Document, error)
	}{
		{"Load by extension", func() (*doc.Document, error) { return doc.Load(named) }},
		{"Load by signature", func() (*doc.Document, error) { return doc.Load(renamed) }},
		{"Read as FormatEPUB", func() (*doc.Document, error) { return doc.Read(bytes.NewReader(data), "x", doc.FormatEPUB) }},
		{"Read as FormatAuto", func() (*doc.Document, error) { return doc.Read(bytes.NewReader(data), "x", doc.FormatAuto) }},
		{"Read by name", func() (*doc.Document, error) {
			return doc.Read(bytes.NewReader(data), "a.epub", doc.FormatOf("a.epub"))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, err := tt.get()
			if err != nil {
				t.Fatal(err)
			}
			if d.WordCount() != want.WordCount() || d.Title() != "Sample Book" || !slices.Equal(headingRows(d), headingRows(want)) {
				t.Errorf("words %d title %q", d.WordCount(), d.Title())
			}
		})
	}
	if doc.FormatOf("A.EPUB") != doc.FormatEPUB {
		t.Error("FormatOf does not know .epub")
	}
}

func TestReadEPUBRefusals(t *testing.T) {
	_, err := doc.Read(strings.NewReader("words"), "a.EPUB", doc.FormatEPUB)
	if !errors.Is(err, doc.ErrUnsupported) || !strings.Contains(err.Error(), "unsupported file type (EPUB)") || !strings.Contains(err.Error(), "a.EPUB") {
		t.Errorf("error %v", err)
	}
	empty := filepath.Join(t.TempDir(), "e.epub")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if d, err := doc.Load(empty); err != nil || d.WordCount() != 0 {
		t.Errorf("empty book: %v %v", d, err)
	}
}

func ExampleParseEPUB() {
	book := bookSpec{toc: "ncx", headings: true}.build(nil)
	d, err := doc.ParseEPUB(bytes.NewReader(book), int64(len(book)), doc.EPUBLimits{})
	fmt.Println(err, d.Title(), "by", d.Author())
	for i, h := range d.Headings() {
		fmt.Println(i, h.Level, h.Title, "parent", h.Parent)
	}
	// Output:
	// <nil> Sample Book by Ann Author, Bob Writer
	// 0 1 One parent -1
	// 1 2 Part A parent 0
	// 2 3 Detail parent 1
	// 3 1 Two parent -1
}

func TestExtractEPUBImage(t *testing.T) {
	data := bookSpec{toc: "ncx", extra: []zipFile{{"OEBPS/img/a b.png", "spaced"}}}.build(t)
	extract := func(src string, max int64) (string, error) {
		var out bytes.Buffer
		err := doc.ExtractEPUBImage(bytes.NewReader(data), int64(len(data)), src, &out, max)
		return out.String(), err
	}
	tests := []struct {
		name, src string
		max       int64
		want      string
		err       string
	}{
		{"an image", "epub:OEBPS/img/pic.png", 100, "png-bytes", ""},
		{"a percent-encoded name", "epub:OEBPS/img/a%20b.png", 100, "spaced", ""},
		{"over the cap", "epub:OEBPS/img/pic.png", 3, "", "larger than"},
		{"missing", "epub:OEBPS/img/none.png", 100, "", "not in the book"},
		{"leaving the book", "epub:../../etc/passwd", 100, "", "not a place in the book"},
		{"not a book source", "OEBPS/img/pic.png", 100, "", "not an image of a book"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extract(tt.src, tt.max)
			if tt.err == "" && err != nil || tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
				t.Fatalf("error %v, want %q", err, tt.err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	if _, err := extract("epub:OEBPS/img/pic.png", 3); !errors.Is(err, doc.ErrTooLarge) {
		t.Errorf("over the cap is %v", err)
	}
	d := parseBook(t, data)
	for _, b := range d.Blocks() {
		if b.Kind == doc.BlockImage && !strings.HasPrefix(b.Raw[strings.Index(b.Raw, "](")+2:], doc.EPUBImageSource) {
			t.Errorf("image block %q does not use the book source", b.Raw)
		}
	}
}

func TestEPUBDRMFailsClosed(t *testing.T) {
	tests := []struct{ name, body string }{
		{"truncated", `<encryption xmlns:enc="http://www.w3.org/2001/04/xmlenc#"><enc:EncryptedData><enc:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes128-cbc"`},
		{"not xml", "\x00\x01 garbage <<<"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := bookSpec{toc: "ncx", extra: []zipFile{{"META-INF/encryption.xml", tt.body}}}.build(t)
			if _, err := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), doc.EPUBLimits{}); !errors.Is(err, doc.ErrProtected) {
				t.Errorf("error %v, want ErrProtected", err)
			}
		})
	}
}

func TestEPUBHeadingsNestByRankWithoutSkippingLevels(t *testing.T) {
	ncx := `<ncx><navMap><navPoint><navLabel><text>Listed</text></navLabel><content src="ch2.xhtml"/></navPoint></navMap></ncx>`
	tests := []struct {
		name string
		spec bookSpec
		want []headingRow
	}{
		{"an unlisted front chapter starts at level 1 and ranks its headings", bookSpec{toc: "ncx", extra: []zipFile{
			{"OEBPS/toc.ncx", ncx},
			{"OEBPS/cover.xhtml", xhtml("c", `<h3>Front</h3><p>a</p><h5>Deeper</h5><p>b</p>`)},
			{"OEBPS/ch2.xhtml", xhtml("c", `<h2>Listed</h2><p>x</p><h4>Skip</h4><p>y</p>`)},
		}}, []headingRow{{1, "Front", -1}, {2, "Deeper", 0}, {1, "Listed", -1}, {2, "Skip", 2}}},
		{"without a table of contents the levels are ranks too", bookSpec{toc: "none", headings: true, extra: []zipFile{
			{"OEBPS/ch1.xhtml", xhtml("c", `<h1>A</h1><p>x</p><h4>B</h4><p>y</p>`)},
			{"OEBPS/ch2.xhtml", xhtml("c", `<h2>C</h2><p>z</p>`)},
		}}, []headingRow{{1, "A", -1}, {3, "B", 0}, {2, "C", 0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parseBook(t, tt.spec.build(t))
			if got := headingRows(d); !slices.Equal(got, tt.want) {
				t.Errorf("headings\n got %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestEPUBBadBytesAreCountedAndTheRestIsRead(t *testing.T) {
	d := parseBook(t, bookSpec{toc: "none", extra: []zipFile{{"OEBPS/ch3.xhtml", xhtml("x", "<p>good \xff\xfe words</p><p>after it</p>")}}}.build(t))
	if !strings.Contains(text(d), "after it") || d.Note() == "" {
		t.Errorf("text %q note %q", text(d), d.Note())
	}
}

// An EPUB 3 package as publishers write it: many <meta property> children with
// text, a namespace declared on <metadata>, CRLF after the declaration, both
// table-of-contents files, a non-linear spine item.
func TestEPUB3PackageWithMetaElementsOpens(t *testing.T) {
	opf := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\r\n" + `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id" prefix="rendition: http://www.idpf.org/vocab/rendition/#" xml:lang="en">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
<dc:identifier id="id">urn:uuid:0000</dc:identifier>
<dc:title id="t1">The Modern Book</dc:title>
<meta refines="#t1" property="title-type">main</meta>
<dc:creator id="c1">A. Writer</dc:creator>
<meta refines="#c1" property="role" scheme="marc:relators">aut</meta>
<meta property="dcterms:modified">2024-01-01T00:00:00Z</meta>
<meta property="rendition:layout">reflowable</meta>
<meta name="cover" content="cover"/>
</metadata>
<manifest>
<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>
<item id="c2" href="c2.xhtml" media-type="application/xhtml+xml"/>
<item id="notes" href="notes.xhtml" media-type="application/xhtml+xml"/>
</manifest>
<spine toc="ncx"><itemref idref="c1"/><itemref idref="c2"/><itemref idref="notes" linear="no"/></spine>
</package>`
	nav := xhtml("Contents", `<nav epub:type="toc"><ol><li><a href="c1.xhtml">First</a></li><li><a href="c2.xhtml">Second</a></li></ol></nav>`)
	ncx := `<?xml version="1.0"?><ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>
<navPoint id="a"><navLabel><text>First</text></navLabel><content src="c1.xhtml"/></navPoint>
<navPoint id="b"><navLabel><text>Second</text></navLabel><content src="c2.xhtml"/></navPoint></navMap></ncx>`
	chapter := func(title, body string) string {
		return "<?xml version=\"1.0\"?>\r\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head><meta charset="utf-8"/><meta name="viewport" content="width=device-width"/><link rel="stylesheet" href="s.css"/><title>` + title + `</title></head><body>` + body + `</body></html>`
	}
	data := zipOf(t,
		zipFile{"mimetype", mimetype},
		zipFile{"META-INF/container.xml", container},
		zipFile{"OEBPS/content.opf", opf},
		zipFile{"OEBPS/nav.xhtml", nav},
		zipFile{"OEBPS/toc.ncx", ncx},
		zipFile{"OEBPS/c1.xhtml", chapter("First", `<h1>First</h1><p>Alpha beta.</p>`)},
		zipFile{"OEBPS/c2.xhtml", chapter("Second", `<h1>Second</h1><p>Gamma delta.</p>`)},
		zipFile{"OEBPS/notes.xhtml", chapter("Notes", `<p>Epsilon.</p>`)},
	)
	d := parseBook(t, data)
	if d.Title() != "The Modern Book" || d.Author() != "A. Writer" {
		t.Errorf("title %q author %q", d.Title(), d.Author())
	}
	if got, want := text(d), "First Alpha beta. Second Gamma delta. Epsilon."; !strings.Contains(got, "Alpha beta.") || !strings.Contains(got, "Gamma delta.") || !strings.Contains(got, "Epsilon.") {
		t.Errorf("text %q, want it to hold %q", got, want)
	}
	if got, want := headingRows(d), []headingRow{{1, "First", -1}, {1, "Second", -1}}; !slices.Equal(got, want) {
		t.Errorf("headings %+v, want %+v", got, want)
	}
}

func TestEPUBBrokenPackageNamesTheLine(t *testing.T) {
	data := zipOf(t,
		zipFile{"mimetype", mimetype},
		zipFile{"META-INF/container.xml", container},
		zipFile{"OEBPS/content.opf", "<package>\n<metadata>\n<item id=\"a"},
	)
	_, err := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), doc.EPUBLimits{})
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("error %v, want the decoder's line", err)
	}
}
