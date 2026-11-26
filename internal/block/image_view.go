package block

import (
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/block/caps"
)

// Mode is how an image is shown.
type Mode int

const (
	Inline Mode = iota // drawn in the reader with the kitty graphics protocol
	Viewer             // opened in the system viewer
	Text               // alt text and the file name only
)

// inlineExts are the formats Load can turn into PNG.
var inlineExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}

// Choose picks how to show the image at src: inline when the terminal draws
// images and the format is one Load reads, else the viewer when the host has
// one, else text.
func Choose(c caps.Caps, src string, haveViewer bool) Mode {
	switch {
	case c.KittyGraphics && inlineExts[strings.ToLower(filepath.Ext(src))]:
		return Inline
	case haveViewer:
		return Viewer
	}
	return Text
}

// Opener makes the command that opens a file in the viewer.
type Opener func(path string) *exec.Cmd

// SystemOpener is the opener for the platform, or nil when there is none or
// its program is not installed (lookPath is exec.LookPath).
func SystemOpener(goos string, getenv func(string) string, lookPath func(string) (string, error)) Opener {
	name := ""
	switch {
	case getenv("TERMUX_VERSION") != "":
		name = "termux-open"
	case goos == "darwin":
		name = "open"
	case goos == "linux" || goos == "freebsd" || goos == "openbsd" || goos == "netbsd":
		name = "xdg-open"
	}
	if name == "" {
		return nil
	}
	if _, err := lookPath(name); err != nil {
		return nil
	}
	return func(path string) *exec.Cmd { return exec.Command(name, path) }
}
