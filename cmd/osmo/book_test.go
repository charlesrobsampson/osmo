package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/block/caps"
	"github.com/charlesrobsampson/osmo/internal/epubtest"
	"github.com/charlesrobsampson/osmo/internal/state"
)

func writeBook(t *testing.T, name string, data []byte) string {
	t.Helper()
	return write(t, name, string(data))
}

func TestOpensEPUB(t *testing.T) {
	noTitle := epubtest.Zip(t,
		epubtest.File{Name: "mimetype", Body: "application/epub+zip"},
		epubtest.File{Name: "META-INF/container.xml", Body: `<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>`},
		epubtest.File{Name: "c.opf", Body: `<package><manifest><item id="a" href="a.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/></spine></package>`},
		epubtest.File{Name: "a.xhtml", Body: `<html><body><h1>Only</h1><p>plain words here</p></body></html>`},
	)
	tests := []struct {
		name, file string
		data       []byte
		wantTitle  string
	}{
		{"the book title is the title row", "book.epub", epubtest.Sample(t), epubtest.Title},
		{"a book renamed without its extension", "book", epubtest.Sample(t), epubtest.Title},
		{"a book with no title shows the file name", "plain.epub", noTitle, "plain.epub"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, true)
			var out, errb bytes.Buffer
			if code := runWith([]string{writeBook(t, tt.file, tt.data)}, &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			v := viewOf(t, f.started)
			if first, _, _ := strings.Cut(v, "\n"); strings.TrimSpace(first) != tt.wantTitle {
				t.Errorf("first row %q, want %q", first, tt.wantTitle)
			}
		})
	}
}

func TestEPUBResumesAndIsCountedLikeAnyDocument(t *testing.T) {
	f, s := resumeEnv(t)
	p := writeBook(t, "book.epub", epubtest.Sample(t))
	if err := s.Save(p, state.Resume{Pos: 10}); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{p}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if v := viewOf(t, f.started); !strings.Contains(v, "Second") {
		t.Errorf("not resumed at the eleventh word of the book:\n%s", v)
	}
}

func TestEPUBRefusals(t *testing.T) {
	drm := epubtest.Zip(t,
		epubtest.File{Name: "mimetype", Body: "application/epub+zip"},
		epubtest.File{Name: "META-INF/encryption.xml", Body: `<encryption xmlns:enc="http://www.w3.org/2001/04/xmlenc#"><enc:EncryptedData><enc:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes128-cbc"/></enc:EncryptedData></encryption>`},
	)
	tests := []struct{ name, path, want string }{
		{"not a zip", write(t, "a.epub", "words"), "unsupported file type (EPUB)"},
		{"drm", writeBook(t, "d.epub", drm), "DRM-protected"},
		{"unsafe name", writeBook(t, "u.epub", epubtest.Zip(t, epubtest.File{Name: "mimetype", Body: "application/epub+zip"}, epubtest.File{Name: "../x", Body: "x"})), "leave its folder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, true)
			var out, errb bytes.Buffer
			if code := runWith([]string{tt.path}, &out, &errb, f.env); code != 1 {
				t.Errorf("code %d, want 1", code)
			}
			if !strings.Contains(errb.String(), tt.want) || f.runs != 0 {
				t.Errorf("stderr %q runs %d", errb.String(), f.runs)
			}
		})
	}
}

func TestBookPicturesAreUnpackedOnDemandIntoTheCache(t *testing.T) {
	f, s := resumeEnv(t)
	f.env.caps = func() caps.Caps { return caps.Caps{KittyGraphics: true} }
	p := writeBook(t, "book.epub", epubtest.Sample(t))
	var out, errb bytes.Buffer
	if code := runWith([]string{p}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	cache := filepath.Join(s.Dir, "cache")
	if files := filesUnder(t, cache); len(files) != 0 {
		t.Fatalf("pictures were unpacked before anyone asked: %v", files)
	}
	_, view := openFirstBlock(t, f.started)
	if !strings.Contains(view, "\U0010EEEE") {
		t.Fatalf("the picture was not drawn:\n%s", view)
	}
	files := filesUnder(t, cache)
	if len(files) != 1 || !strings.HasSuffix(files[0], ".png") || strings.Contains(files[0], "pic") {
		t.Errorf("cache holds %v, want one .png named by hash", files)
	}
	for _, name := range filesUnder(t, s.Dir) {
		if !strings.HasPrefix(name, "cache/") && !strings.HasSuffix(name, ".json") {
			t.Errorf("stray file %s in the state directory", name)
		}
	}
}

func TestBookPictureResolver(t *testing.T) {
	dir := t.TempDir()
	store := &state.Store{Dir: dir}
	p := writeBook(t, "book.epub", epubtest.Sample(t))
	resolve := bookImages(p, store)

	first, err := resolve("epub:OEBPS/img/pic.png")
	if err != nil {
		t.Fatal(err)
	}
	again, err := resolve("epub:OEBPS/img/pic.png")
	if err != nil || again != first {
		t.Errorf("second ask: %q %v, want the file reused (%q)", again, err, first)
	}
	if rel, err := filepath.Rel(dir, first); err != nil || strings.HasPrefix(rel, "..") {
		t.Errorf("%s is not under the state directory", first)
	}
	if got, err := os.ReadFile(first); err != nil || !bytes.Equal(got, epubtest.PNG(t)) {
		t.Errorf("unpacked picture differs: %v", err)
	}
	for _, src := range []string{"epub:OEBPS/img/none.png", "epub:../../etc/passwd", "OEBPS/img/pic.png"} {
		if got, err := resolve(src); err == nil {
			t.Errorf("%s resolved to %s", src, got)
		}
	}
	if files := filesUnder(t, dir); len(files) != 1 {
		t.Errorf("failed lookups left files behind: %v", files)
	}
	if bookImages(p, &state.Store{}) != nil || bookImages(p, nil) != nil {
		t.Error("without a state directory there is nowhere to unpack to")
	}
}

func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
