package doc_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

type zipFile struct{ name, body string }

// zipOf writes files into a zip, the first one stored as an EPUB's mimetype is.
func zipOf(tb testing.TB, files ...zipFile) []byte {
	if tb != nil {
		tb.Helper()
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, f := range files {
		method := zip.Deflate
		if i == 0 {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: method})
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

const (
	mimetype  = "application/epub+zip"
	container = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
 <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`
)

func xhtml(title, body string) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>` + title + `</title><style>p { color: red }</style><script>var hidden = 1;</script></head><body>` + body + `</body></html>`
}

// bookSpec is a synthetic book: which table of contents it carries and what extra
// files it holds.
type bookSpec struct {
	toc       string // "ncx", "nav", "both", "none"
	headings  bool   // chapters hold h1-h3, so they can give the tree without a table of contents
	noTitle   bool
	extraSpec string // extra manifest/spine lines
	extra     []zipFile
}

const (
	chapterOne = `<h1 id="one">One</h1>
<p>Hello <em>bright</em> <b>world</b>&nbsp;again &mdash; fine.</p>
<p>Second<br/>line here.</p>
<ul><li>item a</li><li>item b</li></ul>
<blockquote><p>quoted words</p></blockquote>
<h2 id="parta">Part A</h2>
<p>Text of A<a href="#n1" epub:type="noteref">1</a>.</p>
<h3>Detail</h3>
<p>Deep words.</p>
<table><tr><th>Name</th><th>Qty</th></tr><tr><td>apple</td><td>3</td></tr></table>
<pre><code class="language-go">x := 1
y := 2</code></pre>
<img src="img/pic.png" alt="A picture"/>
<aside id="n1" epub:type="footnote"><p>Footnote text.</p></aside>`
	chapterTwo   = `<h1>Two</h1><p>Second chapter.</p>`
	chapterThree = `<p>Unlisted chapter words.</p>`
	coverBody    = `<div><img src="img/cover.png" alt="Cover"/></div>`
)

func ncxDoc() string {
	return `<?xml version="1.0"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
<head><meta name="dtb:uid" content="x"/></head><docTitle><text>Sample Book</text></docTitle>
<navMap>
 <navPoint id="n1"><navLabel><text>One</text></navLabel><content src="ch1.xhtml"/>
  <navPoint id="n2"><navLabel><text>Part A</text></navLabel><content src="ch1.xhtml#parta"/></navPoint>
 </navPoint>
 <navPoint id="n3"><navLabel><text>Two</text></navLabel><content src="ch2.xhtml"/></navPoint>
</navMap></ncx>`
}

func navDoc() string {
	return `<?xml version="1.0"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head><body>
<nav epub:type="landmarks"><ol><li><a href="cover.xhtml">Cover</a></li></ol></nav>
<nav epub:type="toc"><ol>
 <li><a href="ch1.xhtml">One</a><ol><li><a href="ch1.xhtml#parta">Part A</a></li></ol></li>
 <li><a href="ch2.xhtml">Two</a></li>
</ol></nav></body></html>`
}

func (s bookSpec) build(tb testing.TB) []byte {
	if tb != nil {
		tb.Helper()
	}
	meta := `<dc:title>Sample Book</dc:title><dc:creator>Ann Author</dc:creator><dc:creator>Bob Writer</dc:creator>`
	if s.noTitle {
		meta = ""
	}
	manifest := `
 <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
 <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
 <item id="ch2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
 <item id="ch3" href="ch3.xhtml" media-type="application/xhtml+xml"/>
 <item id="pic" href="img/pic.png" media-type="image/png"/>
 <item id="coverimg" href="img/cover.png" media-type="image/png"/>`
	spineAttr := ""
	if s.toc == "ncx" || s.toc == "both" {
		manifest += `<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>`
		spineAttr = ` toc="ncx"`
	}
	if s.toc == "nav" || s.toc == "both" {
		manifest += `<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>`
	}
	opf := fmt.Sprintf(`<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">%s</metadata>
<manifest>%s%s</manifest>
<spine%s><itemref idref="cover"/><itemref idref="ch1"/><itemref idref="ch2"/><itemref idref="ch3" linear="no"/></spine></package>`,
		meta, manifest, strings.SplitN(s.extraSpec, "|", 2)[0], spineAttr)
	if _, spine, ok := strings.Cut(s.extraSpec, "|"); ok {
		opf = strings.Replace(opf, "</spine>", spine+"</spine>", 1)
	}
	c1, c2, c3 := chapterOne, chapterTwo, chapterThree
	if !s.headings {
		c1 = strings.NewReplacer(`<h1 id="one">One</h1>`, `<p>Opening.</p>`, `<h2 id="parta">Part A</h2>`, `<p>Middle.</p>`, `<h3>Detail</h3>`, `<p>Detail.</p>`).Replace(c1)
		c2 = `<p>Second chapter.</p>`
	}
	files := []zipFile{
		{"mimetype", mimetype},
		{"META-INF/container.xml", container},
		{"OEBPS/content.opf", opf},
		{"OEBPS/cover.xhtml", xhtml("Cover Page", coverBody)},
		{"OEBPS/ch1.xhtml", xhtml("Chapter One File", c1)},
		{"OEBPS/ch2.xhtml", xhtml("Chapter Two File", c2)},
		{"OEBPS/ch3.xhtml", xhtml("", c3)},
		{"OEBPS/img/pic.png", "png-bytes"},
		{"OEBPS/img/cover.png", "cover-bytes"},
	}
	if s.toc == "ncx" || s.toc == "both" {
		files = append(files, zipFile{"OEBPS/toc.ncx", ncxDoc()})
	}
	if s.toc == "nav" || s.toc == "both" {
		files = append(files, zipFile{"OEBPS/nav.xhtml", navDoc()})
	}
	return zipOf(tb, append(files, s.extra...)...)
}
