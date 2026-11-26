package block

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// maxImageBytes keeps a stray huge file from being read whole into memory.
const maxImageBytes = 32 << 20

// maxImagePixels keeps a small file that declares a huge picture from being
// decoded into gigabytes.
const maxImagePixels = 64 << 20

// Image is the parts of an image block's source, ![alt](src "title").
type Image struct {
	Alt, Src, Title string
}

// ParseImage reads an image in the form doc writes it.
func ParseImage(raw string) (Image, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "![") || !strings.HasSuffix(raw, ")") {
		return Image{}, fmt.Errorf("parse image %q: not ![alt](src)", raw)
	}
	altEnd := strings.Index(raw, "](")
	if altEnd < 0 {
		return Image{}, fmt.Errorf("parse image %q: no ](", raw)
	}
	img := Image{Alt: raw[2:altEnd]}
	rest := raw[altEnd+2 : len(raw)-1]
	if strings.HasPrefix(rest, "<") {
		end := strings.Index(rest, ">")
		if end < 0 {
			return Image{}, fmt.Errorf("parse image %q: unclosed <", raw)
		}
		img.Src, rest = rest[1:end], rest[end+1:]
	} else {
		src, after, _ := strings.Cut(rest, " ")
		img.Src, rest = src, after
	}
	if title := strings.TrimSpace(rest); len(title) >= 2 && strings.HasPrefix(title, `"`) && strings.HasSuffix(title, `"`) {
		img.Title = strings.ReplaceAll(title[1:len(title)-1], `\"`, `"`)
	}
	if img.Src == "" {
		return Image{}, fmt.Errorf("parse image %q: no source", raw)
	}
	return img, nil
}

// Resolve finds the file src names, relative to dir. Remote sources are
// refused: osmo does not touch the network. A directory or a missing file is
// an error here, so the viewer is never started on nothing.
func Resolve(dir, src string) (string, error) {
	if u, err := url.Parse(src); err == nil && u.Scheme != "" && len(u.Scheme) > 1 {
		return "", fmt.Errorf("image %s: %s sources are not fetched", src, u.Scheme)
	}
	path := src
	if unescaped, err := url.PathUnescape(src); err == nil {
		path = unescaped
	}
	if !filepath.IsAbs(path) {
		if dir == "" {
			return "", fmt.Errorf("image %s: no directory to look in", src)
		}
		path = filepath.Join(dir, path)
	}
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return "", fmt.Errorf("image %s: %w", src, err)
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("image %s: not a file", src)
	case info.Size() > maxImageBytes:
		return "", fmt.Errorf("image %s: %d bytes is too large to show", src, info.Size())
	}
	return path, nil
}

// ErrFormat says a file is not a format shown inline.
var ErrFormat = errors.New("not a format shown inline")

// Loaded is an image ready for the terminal: PNG bytes and the size in pixels.
type Loaded struct {
	PNG  []byte
	W, H int
}

// Load reads the image at path. PNG is passed through as it is; JPEG and GIF
// are converted, since the terminal takes PNG. A file that is some other
// format gives ErrFormat.
func Load(path string) (Loaded, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Loaded{}, fmt.Errorf("load image %s: %w", path, err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Loaded{}, fmt.Errorf("load image %s: %w: %w", path, ErrFormat, err)
	}
	if cfg.Width*cfg.Height > maxImagePixels || cfg.Width <= 0 || cfg.Height <= 0 {
		return Loaded{}, fmt.Errorf("load image %s: %dx%d pixels is too large to show", path, cfg.Width, cfg.Height)
	}
	if format == "png" {
		return Loaded{data, cfg.Width, cfg.Height}, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Loaded{}, fmt.Errorf("decode image %s: %w", path, err)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return Loaded{}, fmt.Errorf("convert image %s: %w", path, err)
	}
	return Loaded{out.Bytes(), cfg.Width, cfg.Height}, nil
}
