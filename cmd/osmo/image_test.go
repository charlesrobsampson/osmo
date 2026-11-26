package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/block/caps"
)

func writeDocWithImage(t *testing.T) (md, dir string) {
	t.Helper()
	dir = t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pic.png"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	md = filepath.Join(dir, "doc.md")
	if err := os.WriteFile(md, []byte("![pic](pic.png)\n\nalpha beta.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return md, dir
}

// openFirstBlock presses space on the reader and runs what it starts.
func openFirstBlock(t *testing.T, m tea.Model) (tea.Model, string) {
	t.Helper()
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if cmd != nil {
		m, _ = m.Update(cmd())
	}
	return m, m.View().Content
}

func TestImagesFollowTheTerminalsCapabilities(t *testing.T) {
	var opened []string
	opener := func(path string) *exec.Cmd {
		opened = append(opened, path)
		return exec.Command("viewer", path)
	}
	tests := []struct {
		name   string
		caps   func() caps.Caps
		opener func(string) *exec.Cmd
		want   string
	}{
		{"kitty draws it", func() caps.Caps { return caps.Caps{KittyGraphics: true} }, opener, "\U0010EEEE"},
		{"no kitty uses the viewer", func() caps.Caps { return caps.Caps{} }, opener, "opened in the viewer"},
		{"nothing known is text", nil, nil, "cannot draw images"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opened = nil
			md, dir := writeDocWithImage(t)
			f := newFakeEnv(nil, true)
			f.env.caps, f.env.opener = tc.caps, tc.opener
			var out, errb bytes.Buffer
			if code := runWith([]string{md}, &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d: %s", code, errb.String())
			}
			_, view := openFirstBlock(t, f.started)
			if !strings.Contains(view, tc.want) {
				t.Fatalf("want %q:\n%s", tc.want, view)
			}
			if tc.want == "opened in the viewer" && (len(opened) != 1 || opened[0] != filepath.Join(dir, "pic.png")) {
				t.Errorf("viewer opened %v", opened)
			}
		})
	}
}

func TestCapabilitiesAreOnlyAskedForADocumentWithImages(t *testing.T) {
	asked := 0
	f := newFakeEnv(nil, true)
	f.env.caps = func() caps.Caps { asked++; return caps.Caps{} }
	var out, errb bytes.Buffer
	runWith([]string{write(t, "a.md", "just words\n")}, &out, &errb, f.env)
	if asked != 0 {
		t.Errorf("asked the terminal %d times for a document with no image", asked)
	}
}
