// Package epubtest builds small synthetic EPUB books for tests, so no real book is
// ever kept in the repository.
package epubtest

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"testing"
)

// Title is the title in the metadata of Sample.
const Title = "The Sample Book"

// File is one entry of an archive.
type File struct{ Name, Body string }

// Zip writes files into a zip archive in the order given; the first is stored,
// as an EPUB's mimetype is.
func Zip(tb testing.TB, files ...File) []byte {
	tb.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, f := range files {
		method := zip.Deflate
		if i == 0 {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: method})
		if err == nil {
			_, err = w.Write([]byte(f.Body))
		}
		if err != nil {
			tb.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// PNG is a small picture.
func PNG(tb testing.TB) []byte {
	tb.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func xhtml(body string) string {
	return `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title></head><body>` + body + `</body></html>`
}

// Sample is a book called Title with a picture as its first page (OEBPS/img/pic.png)
// and two chapters listed in a toc.ncx. The first chapter holds the picture again and
// the second a table.
func Sample(tb testing.TB) []byte {
	tb.Helper()
	return Zip(tb,
		File{"mimetype", "application/epub+zip"},
		File{"META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		File{"OEBPS/content.opf", `<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + Title + `</dc:title><dc:creator>Ann Author</dc:creator></metadata>
<manifest><item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/><item id="c2" href="c2.xhtml" media-type="application/xhtml+xml"/>
<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="pic" href="img/pic.png" media-type="image/png"/></manifest>
<spine toc="ncx"><itemref idref="pic"/><itemref idref="c1"/><itemref idref="c2"/></spine></package>`},
		File{"OEBPS/toc.ncx", `<ncx><navMap><navPoint><navLabel><text>Chapter One</text></navLabel><content src="c1.xhtml"/></navPoint>
<navPoint><navLabel><text>Chapter Two</text></navLabel><content src="c2.xhtml"/></navPoint></navMap></ncx>`},
		File{"OEBPS/c1.xhtml", xhtml(`<h1>Chapter One</h1><p>Hello <em>wide</em> world.</p><img src="img/pic.png" alt="the pic"/><p>After the picture.</p>`)},
		File{"OEBPS/c2.xhtml", xhtml(`<h1>Chapter Two</h1><p>Second chapter words.</p><table><tr><th>a</th></tr><tr><td>1</td></tr></table>`)},
		File{"OEBPS/img/pic.png", string(PNG(tb))},
	)
}
