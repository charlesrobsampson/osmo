package doc_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/doc"
)

// checkBook is what any document must satisfy, however odd the book it came from.
func checkBook(t *rapid.T, d *doc.Document) {
	checkTree(t, d)
	prev := 0
	for i, h := range d.Headings() {
		if h.Pos < prev || h.Pos > d.WordCount() {
			t.Fatalf("heading %d at %d, after %d of %d words", i, h.Pos, prev, d.WordCount())
		}
		prev = h.Pos
	}
	prev = 0
	for i, b := range d.Blocks() {
		if b.Pos < prev || b.Pos > d.WordCount() {
			t.Fatalf("block %d at %d, after %d of %d words", i, b.Pos, prev, d.WordCount())
		}
		prev = b.Pos
	}
}

func TestParseEPUBNeverPanicsOnAnyBytes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rapid.OneOf(rapid.SliceOf(rapid.Byte()), rapid.Just([]byte("PK\x03\x04mimetypeapplication/epub+zip"))).Draw(t, "in")
		if d, err := doc.ParseEPUB(bytes.NewReader(in), int64(len(in)), doc.EPUBLimits{}); err == nil {
			checkBook(t, d)
		}
		doc.Detect("a.epub", int64(len(in)), in[:min(len(in), doc.SniffBytes)])
		_, _ = doc.Read(bytes.NewReader(in), "x", doc.FormatAuto)
	})
}

var markup = rapid.SampledFrom([]string{
	"<p>", "</p>", "<h1>", "</h1>", "<h2 id=\"a\">", "</h2>", "<h4>", "</h4>", "<div id=\"b\">", "</div>", "<b>", "</b>", "<br>", "<br/>",
	"<table>", "<tr>", "<td>", "</td>", "</tr>", "</table>", "<pre>", "</pre>", "<code>", "</code>", "<img src=\"i.png\" alt=\"x\">",
	"<img src=\"../../x.png\">", "<svg>", "</svg>", "<script>", "</script>", "<ul><li>", "</li></ul>", "&nbsp;", "&bogus;", "&#xD800;",
	"word", "two words.", "é", "<", ">", "&", "<!--", "-->", "<![CDATA[x]]>", "</a>", "<a id=\"c\">", "\x00", "\xff",
})

func TestParseEPUBOfArbitraryContentKeepsTheTreeSound(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		chapter := func(label string) string {
			return strings.Join(rapid.SliceOfN(markup, 0, 40).Draw(t, label), "")
		}
		hrefs := rapid.SampledFrom([]string{"c1.xhtml", "c2.xhtml", "c1.xhtml#a", "c2.xhtml#b", "c1.xhtml#c", "gone.xhtml", "../x", "http://a/b", ""})
		var points strings.Builder
		nest := rapid.SliceOfN(rapid.Bool(), 0, 12).Draw(t, "nest")
		open := 0
		for i, down := range nest {
			if !down && open > 0 {
				points.WriteString("</navPoint>")
				open--
			}
			fmt.Fprintf(&points, `<navPoint><navLabel><text>T%d</text></navLabel><content src="%s"/>`, i, hrefs.Draw(t, "href"))
			open++
		}
		points.WriteString(strings.Repeat("</navPoint>", open))
		useTOC := rapid.Bool().Draw(t, "toc")
		files := []zipFile{
			{"mimetype", mimetype},
			{"META-INF/container.xml", container},
			{"OEBPS/content.opf", `<package><metadata><title>T</title></metadata><manifest>
<item id="1" href="c1.xhtml" media-type="application/xhtml+xml"/><item id="2" href="c2.xhtml" media-type="text/html"/>
<item id="n" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="i" href="i.png" media-type="image/png"/></manifest>
<spine toc="n"><itemref idref="1"/><itemref idref="i"/><itemref idref="2"/><itemref idref="zz"/></spine></package>`},
			{"OEBPS/c1.xhtml", chapter("c1")},
			{"OEBPS/c2.xhtml", chapter("c2")},
			{"OEBPS/i.png", "x"},
		}
		if useTOC {
			files = append(files, zipFile{"OEBPS/toc.ncx", "<ncx><navMap>" + points.String() + "</navMap></ncx>"})
		}
		data := zipOf(nil, files...)
		d, err := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), doc.EPUBLimits{})
		if err != nil {
			t.Fatal(err)
		}
		checkBook(t, d)
		again, _ := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), doc.EPUBLimits{})
		if again.WordCount() != d.WordCount() || again.HeadingCount() != d.HeadingCount() {
			t.Fatal("two parses of the same book differ")
		}
	})
}

func TestParseEPUBOfArbitraryZipEntries(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		names := rapid.SliceOfN(rapid.OneOf(
			rapid.StringMatching(`[a-zA-Z0-9_./\\-]{0,30}`),
			rapid.SampledFrom([]string{"META-INF/container.xml", "OEBPS/content.opf", "../x", "/abs", "a/../../b", "META-INF/encryption.xml"}),
		), 0, 8).Draw(t, "names")
		var files []zipFile
		for _, n := range names {
			body := rapid.String().Draw(t, "body")
			if strings.HasSuffix(n, "/") {
				body = ""
			}
			files = append(files, zipFile{n, body})
		}
		data := zipOf(nil, files...)
		lim := doc.EPUBLimits{MaxUncompressed: int64(rapid.IntRange(1, 4000).Draw(t, "bytes")), MaxEntries: rapid.IntRange(1, 10).Draw(t, "entries")}
		d, err := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), lim)
		if err == nil {
			checkBook(t, d)
		}
		for _, n := range names {
			if strings.Contains(strings.ReplaceAll(n, `\`, "/"), "../") || strings.HasPrefix(n, "/") {
				if err == nil {
					t.Fatalf("an entry named %q was accepted", n)
				}
			}
		}
	})
}

func BenchmarkParseEPUB(b *testing.B) {
	chapter := strings.Repeat("<p>Some words in a paragraph, with <em>emphasis</em> and &mdash; an entity. Another sentence follows.</p>\n", 400)
	var manifest, spine strings.Builder
	files := []zipFile{{"mimetype", mimetype}, {"META-INF/container.xml", container}}
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&manifest, `<item id="c%d" href="c%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, i)
		files = append(files, zipFile{fmt.Sprintf("OEBPS/c%d.xhtml", i), xhtml("c", fmt.Sprintf("<h1>Chapter %d</h1>", i)+chapter)})
	}
	files = append(files, zipFile{"OEBPS/content.opf", `<package><metadata/><manifest>` + manifest.String() + `</manifest><spine>` + spine.String() + `</spine></package>`})
	data := zipOf(b, files...)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := doc.ParseEPUB(bytes.NewReader(data), int64(len(data)), doc.EPUBLimits{}); err != nil {
			b.Fatal(err)
		}
	}
}
