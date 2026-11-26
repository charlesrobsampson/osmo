package block

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/internal/block/caps"
)

func TestParseImage(t *testing.T) {
	tests := []struct {
		name, raw string
		want      Image
		wantErr   bool
	}{
		{"plain", "![pic](a.png)", Image{Alt: "pic", Src: "a.png"}, false},
		{"title", `![pic](a.png "A title")`, Image{"pic", "a.png", "A title"}, false},
		{"escaped quote in title", `![pic](a.png "say \"hi\"")`, Image{"pic", "a.png", `say "hi"`}, false},
		{"angle brackets with spaces", "![pic](<my pic.png>)", Image{Alt: "pic", Src: "my pic.png"}, false},
		{"angle brackets and title", `![x](<my pic.png> "t")`, Image{"x", "my pic.png", "t"}, false},
		{"empty alt", "![](a.png)", Image{Src: "a.png"}, false},
		{"brackets in alt", "![a [b]](a.png)", Image{Alt: "a [b]", Src: "a.png"}, false},
		{"title with ](", `![a](x.png "see ](here")`, Image{"a", "x.png", "see ](here"}, false},
		{"not an image", "hello", Image{}, true},
		{"no source", "![x]()", Image{}, true},
		{"unclosed angle", "![x](<a.png)", Image{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseImage(tc.raw)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("got %+v, %v; want %+v, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

func testImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.RGBA{255, 0, 0, 255})
	}
	return img
}

func writeImage(t *testing.T, dir, name string, enc func(*bytes.Buffer, image.Image) error, w, h int) {
	t.Helper()
	var buf bytes.Buffer
	if err := enc(&buf, testImage(w, h)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveAndLoad(t *testing.T) {
	dir := t.TempDir()
	writeImage(t, dir, "a.png", func(b *bytes.Buffer, i image.Image) error { return png.Encode(b, i) }, 4, 2)
	writeImage(t, dir, "b.jpg", func(b *bytes.Buffer, i image.Image) error { return jpeg.Encode(b, i, nil) }, 6, 3)
	writeImage(t, dir, "c.gif", func(b *bytes.Buffer, i image.Image) error { return gif.Encode(b, i, nil) }, 8, 4)
	writeImage(t, dir, "my pic.png", func(b *bytes.Buffer, i image.Image) error { return png.Encode(b, i) }, 2, 2)
	os.WriteFile(filepath.Join(dir, "corrupt.png"), []byte("not a png"), 0o600)
	os.WriteFile(filepath.Join(dir, "empty.png"), nil, 0o600)
	os.WriteFile(filepath.Join(dir, "d.svg"), []byte("<svg/>"), 0o600)
	os.Mkdir(filepath.Join(dir, "folder"), 0o700)
	os.Mkdir(filepath.Join(dir, "sub"), 0o700)
	absolute := filepath.Join(dir, "a.png")

	tests := []struct {
		name, dir, src string
		w, h           int
		resolveErr     string
		loadErr        error
	}{
		{name: "png", dir: dir, src: "a.png", w: 4, h: 2},
		{name: "jpeg is converted", dir: dir, src: "b.jpg", w: 6, h: 3},
		{name: "gif is converted", dir: dir, src: "c.gif", w: 8, h: 4},
		{name: "percent escapes", dir: dir, src: "my%20pic.png", w: 2, h: 2},
		{name: "absolute path ignores dir", dir: "", src: absolute, w: 4, h: 2},
		{name: "parent directory", dir: filepath.Join(dir, "sub"), src: "../a.png", w: 4, h: 2},
		{name: "missing", dir: dir, src: "nope.png", resolveErr: "no such file"},
		{name: "directory", dir: dir, src: "folder", resolveErr: "not a file"},
		{name: "remote", dir: dir, src: "https://example.test/a.png", resolveErr: "not fetched"},
		{name: "data uri", dir: dir, src: "data:image/png;base64,AAAA", resolveErr: "not fetched"},
		{name: "relative with no directory", dir: "", src: "a.png", resolveErr: "no directory"},
		{name: "corrupt", dir: dir, src: "corrupt.png", loadErr: ErrFormat},
		{name: "empty file", dir: dir, src: "empty.png", loadErr: ErrFormat},
		{name: "svg", dir: dir, src: "d.svg", loadErr: ErrFormat},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path, err := Resolve(tc.dir, tc.src)
			if tc.resolveErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.resolveErr) {
					t.Fatalf("Resolve error = %v, want %q", err, tc.resolveErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := Load(path)
			if tc.loadErr != nil {
				if !errors.Is(err, tc.loadErr) {
					t.Fatalf("Load error = %v, want %v", err, tc.loadErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(got.PNG))
			if err != nil || format != "png" || cfg.Width != tc.w || cfg.Height != tc.h || got.W != tc.w || got.H != tc.h {
				t.Fatalf("got %dx%d (%s, %v), want png %dx%d", got.W, got.H, format, err, tc.w, tc.h)
			}
		})
	}
}

func TestResolveUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "a.png")
	os.WriteFile(p, []byte("x"), 0o000)
	path, err := Resolve(dir, "a.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "permission") {
		t.Fatalf("want a permission error, got %v", err)
	}
}

var chunkRE = regexp.MustCompile(`(?s)\x1b_G([^;\x1b]*);([^\x1b]*)\x1b\\`)

func TestTransmit(t *testing.T) {
	for _, size := range []int{0, 1, 3071, 3072, 3073, 10000, 100000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			payload := bytes.Repeat([]byte{0xAB, 0x01, 0xFF}, size/3+1)[:size]
			chunks := chunkRE.FindAllStringSubmatch(Transmit(7, payload), -1)
			wantChunks := max((len(base64.StdEncoding.EncodeToString(payload))+chunkSize-1)/chunkSize, 1)
			if len(chunks) != wantChunks {
				t.Fatalf("%d chunks, want %d", len(chunks), wantChunks)
			}
			var joined strings.Builder
			for i, c := range chunks {
				ctrl, data := c[1], c[2]
				last := i == len(chunks)-1
				if strings.Contains(ctrl, "m=0") != last || strings.Contains(ctrl, "m=1") == last {
					t.Errorf("chunk %d of %d has control %q", i, len(chunks), ctrl)
				}
				if first := strings.Contains(ctrl, "a=t"); first != (i == 0) {
					t.Errorf("chunk %d: control keys %q", i, ctrl)
				}
				if i == 0 && (!strings.Contains(ctrl, "i=7") || !strings.Contains(ctrl, "f=100") || !strings.Contains(ctrl, "q=2")) {
					t.Errorf("first chunk control %q lacks id, format or quiet", ctrl)
				}
				if len(data) > chunkSize || (!last && len(data) != chunkSize) {
					t.Errorf("chunk %d carries %d bytes", i, len(data))
				}
				joined.WriteString(data)
			}
			got, err := base64.StdEncoding.DecodeString(joined.String())
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("payload does not round trip: %v", err)
			}
		})
	}
}

func TestTransmitRoundTripsAnyPayload(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		payload := rapid.SliceOfN(rapid.Byte(), 0, 20000).Draw(t, "payload")
		var joined strings.Builder
		for _, c := range chunkRE.FindAllStringSubmatch(Transmit(1, payload), -1) {
			joined.WriteString(c[2])
		}
		got, err := base64.StdEncoding.DecodeString(joined.String())
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("round trip failed: %v", err)
		}
	})
}

func TestPlaceAndDelete(t *testing.T) {
	if got, want := Place(9, 20, 5), "\x1b_Ga=p,U=1,i=9,c=20,r=5,q=2\x1b\\"; got != want {
		t.Errorf("Place = %q, want %q", got, want)
	}
	if got, want := Delete(9), "\x1b_Ga=d,d=I,i=9,q=2\x1b\\"; got != want {
		t.Errorf("Delete = %q, want %q", got, want)
	}
}

func TestPlaceholders(t *testing.T) {
	rows := Placeholders(42, 3, 2)
	if len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	for i, r := range rows {
		if !strings.HasPrefix(r, "\x1b[38;5;42m") || !strings.HasSuffix(r, "\x1b[39m") || strings.Count(r, "\U0010EEEE") != 3 {
			t.Errorf("row %d = %q", i, r)
		}
	}
	if rows[0] == rows[1] {
		t.Error("rows must carry different row numbers")
	}
}

func TestFit(t *testing.T) {
	tests := []struct {
		name             string
		w, h, maxC, maxR int
		cols, rows       int
	}{
		{"wide image fills the width", 800, 200, 40, 20, 40, 5},
		{"tall image fills the height", 200, 800, 40, 10, 5, 10},
		{"square, width bound", 100, 100, 10, 20, 10, 5},
		{"square, height bound", 100, 100, 40, 5, 10, 5},
		{"tiny still gets a cell", 1, 1, 40, 20, 40, 20},
		{"no room", 100, 100, 0, 5, 0, 0},
		{"empty image", 0, 0, 10, 10, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, r := Fit(tc.w, tc.h, tc.maxC, tc.maxR)
			if tc.name == "tiny still gets a cell" {
				if c < 1 || r < 1 || c > tc.maxC || r > tc.maxR {
					t.Fatalf("got %dx%d", c, r)
				}
				return
			}
			if c != tc.cols || r != tc.rows {
				t.Fatalf("got %dx%d, want %dx%d", c, r, tc.cols, tc.rows)
			}
		})
	}
}

func TestFitStaysInside(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w, h := rapid.IntRange(1, 5000).Draw(t, "w"), rapid.IntRange(1, 5000).Draw(t, "h")
		mc, mr := rapid.IntRange(1, 400).Draw(t, "cols"), rapid.IntRange(1, 400).Draw(t, "rows")
		c, r := Fit(w, h, mc, mr)
		if c < 1 || r < 1 || c > min(mc, maxCells) || r > min(mr, maxCells) {
			t.Fatalf("Fit(%d,%d,%d,%d) = %dx%d", w, h, mc, mr, c, r)
		}
	})
}

func TestChoose(t *testing.T) {
	kitty, none := caps.Caps{KittyGraphics: true}, caps.Caps{}
	tests := []struct {
		name   string
		caps   caps.Caps
		src    string
		viewer bool
		want   Mode
	}{
		{"kitty png", kitty, "a.png", true, Inline},
		{"kitty upper case jpeg", kitty, "A.JPG", false, Inline},
		{"kitty gif", kitty, "a.gif", true, Inline},
		{"kitty svg goes to the viewer", kitty, "a.svg", true, Viewer},
		{"kitty svg without viewer is text", kitty, "a.svg", false, Text},
		{"no kitty with viewer", none, "a.png", true, Viewer},
		{"no kitty, no viewer", none, "a.png", false, Text},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Choose(tc.caps, tc.src, tc.viewer); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestSystemOpener(t *testing.T) {
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i+1 < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	tests := []struct {
		name, goos string
		getenv     func(string) string
		want       string
	}{
		{"mac", "darwin", env(), "open"},
		{"linux", "linux", env(), "xdg-open"},
		{"termux", "linux", env("TERMUX_VERSION", "0.118"), "termux-open"},
		{"windows has none", "windows", env(), ""},
		{"not installed", "linux", env("MISSING", "1"), ""},
	}
	found := func(name string) (string, error) { return "/bin/" + name, nil }
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			look := found
			if tc.getenv("MISSING") != "" {
				look = func(string) (string, error) { return "", errors.New("not found") }
			}
			op := SystemOpener(tc.goos, tc.getenv, look)
			if tc.want == "" {
				if op != nil {
					t.Fatal("want no opener")
				}
				return
			}
			cmd := op("/x/a.png")
			if filepath.Base(cmd.Args[0]) != tc.want || cmd.Args[1] != "/x/a.png" {
				t.Fatalf("got %v", cmd.Args)
			}
		})
	}
}

func TestLoadRefusesAHugeDeclaredSize(t *testing.T) {
	// A GIF header declaring 60000x60000 pixels, with no data behind it.
	hdr := []byte("GIF89a\x60\xea\x60\xea\x00\x00\x00;")
	p := filepath.Join(t.TempDir(), "big.gif")
	if err := os.WriteFile(p, hdr, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("got %v, want a too large error", err)
	}
}
