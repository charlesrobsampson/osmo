package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/state"
)

// maxBookImage is the most one picture of a book may unpack to.
const maxBookImage = 32 << 20

var bookImageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true}

// bookImages finds the pictures of the book at bookPath for the reader. A picture
// is unpacked, when first asked for and never before, into the state directory's
// cache under a name made from the book and the picture, so nothing in the book
// chooses where a file goes. It is nil when there is no state directory.
func bookImages(bookPath string, store *state.Store) func(src string) (string, error) {
	if store == nil || store.Dir == "" {
		return nil
	}
	return func(src string) (string, error) {
		f, err := os.Open(bookPath)
		if err != nil {
			return "", fmt.Errorf("open book %s: %w", bookPath, err)
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return "", fmt.Errorf("open book %s: %w", bookPath, err)
		}
		abs, err := filepath.Abs(bookPath)
		if err != nil {
			return "", fmt.Errorf("open book %s: %w", bookPath, err)
		}
		// Size and time are in the name, so an edited book gets a fresh folder.
		book := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d", abs, info.Size(), info.ModTime().UnixNano()))
		dir := filepath.Join(store.Dir, "cache", "epub", hex.EncodeToString(book[:8]))
		ext := strings.ToLower(path.Ext(strings.TrimPrefix(src, doc.EPUBImageSource)))
		if !bookImageExts[ext] {
			ext = ".img"
		}
		picture := sha256.Sum256([]byte(src))
		target := filepath.Join(dir, hex.EncodeToString(picture[:8])+ext)
		if _, err := os.Stat(target); err == nil {
			return target, nil
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("make image cache %s: %w", dir, err)
		}
		tmp, err := os.CreateTemp(dir, ".osmo-save-*.tmp")
		if err != nil {
			return "", fmt.Errorf("unpack image %s: %w", src, err)
		}
		defer os.Remove(tmp.Name()) // a no-op once the rename has moved it
		err = doc.ExtractEPUBImage(f, info.Size(), src, tmp, maxBookImage)
		if closeErr := tmp.Close(); err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(tmp.Name(), target)
		}
		if err != nil {
			return "", err
		}
		return target, nil
	}
}
