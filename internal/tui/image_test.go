package tui

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/block/caps"
)

const imageText_ = "![the pic](a.png)\n\nalpha beta.\n\n```mermaid\ngraph TD\n  A-->B\n```\n"

var (
	kittyCaps = caps.Caps{KittyGraphics: true, Color: caps.ColorTrue}
	tallWin   = tea.WindowSizeMsg{Width: 80, Height: 24}
)

// imageDir is a directory holding a.png, 40 by 20 pixels.
func imageDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.png"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// fakeViewer records what it was asked to open. The command it makes is never
// run: the program runs it, and the tests only check what it was made for.
type fakeViewer struct{ opened []string }

func (f *fakeViewer) open(path string) *exec.Cmd {
	f.opened = append(f.opened, path)
	return exec.Command("viewer", path)
}

func newImageTest(t *testing.T, text string, o Options) Model {
	t.Helper()
	m := newBlockTest(t, text, o)
	m, _ = send(t, m, tallWin)
	return m
}

// settle runs cmd and feeds what comes back to the model, as the program
// would, and returns what was written raw to the terminal.
func settle(t *testing.T, m Model, cmd tea.Cmd) (Model, string) {
	t.Helper()
	var raw strings.Builder
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case tea.RawMsg:
			raw.WriteString(msg.Msg.(string))
		default:
			var next tea.Cmd
			m, next = send(t, m, msg)
			queue = append(queue, next)
		}
	}
	return m, raw.String()
}

// press sends a key and settles what it starts.
func pressKey(t *testing.T, m Model, k tea.Msg) (Model, string) {
	t.Helper()
	m, cmd := send(t, m, k)
	return settle(t, m, cmd)
}

func placeholderRows(m Model) int {
	n := 0
	for _, l := range strings.Split(m.Render(), "\n") {
		if strings.Contains(l, "\U0010EEEE") {
			n++
		}
	}
	return n
}

func TestImageInline(t *testing.T) {
	m := newImageTest(t, imageText_, Options{Color: true, Caps: kittyCaps, ImageDir: imageDir(t)})
	if got := m.Render(); !strings.Contains(got, "[image · b to view]") || strings.Contains(got, "\U0010EEEE") {
		t.Fatalf("before opening only the placeholder shows:\n%s", got)
	}

	m, raw := pressKey(t, m, bKey)
	if !strings.Contains(raw, "a=t,f=100,i=1,q=2,m=") || !strings.Contains(raw, "a=p,U=1,i=1,") {
		t.Fatalf("opening should send and place the image, wrote %q", raw)
	}
	if strings.Index(raw, "a=t") > strings.Index(raw, "a=p") {
		t.Error("the image must be sent before it is placed")
	}
	if n := placeholderRows(m); n < 5 {
		t.Fatalf("want the image drawn over several rows, got %d:\n%s", n, m.Render())
	}
	if got := m.Render(); !strings.Contains(got, "space resumes") {
		t.Errorf("the open view keeps its header:\n%s", got)
	}

	m, raw = pressKey(t, m, escape)
	if raw != block.Delete(1) || placeholderRows(m) != 0 {
		t.Fatalf("esc should delete the image, wrote %q:\n%s", raw, m.Render())
	}

	m, _ = pressKey(t, m, bKey)
	m, raw = pressKey(t, m, space)
	if raw != block.Delete(1) || placeholderRows(m) != 0 || m.engine.Pos() == 0 && strings.Contains(m.Render(), "image") {
		t.Fatalf("resuming should delete the image and leave the block, wrote %q:\n%s", raw, m.Render())
	}
}

func TestImageIsPlacedAgainWhenTheRoomChanges(t *testing.T) {
	m := newImageTest(t, imageText_, Options{Color: true, Caps: kittyCaps, ImageDir: imageDir(t)})
	m, _ = pressKey(t, m, bKey)
	before := placeholderRows(m)
	m, raw := pressKey(t, m, tea.WindowSizeMsg{Width: 40, Height: 14})
	if !strings.Contains(raw, "a=p,U=1,i=1,") || strings.Contains(raw, "a=t") {
		t.Fatalf("a resize should place again without sending again, wrote %q", raw)
	}
	if after := placeholderRows(m); after == 0 || after >= before {
		t.Errorf("rows %d -> %d, want fewer but some", before, after)
	}
}

func TestImageAnswerForAClosedBlockIsDropped(t *testing.T) {
	m := newImageTest(t, imageText_, Options{Color: true, Caps: kittyCaps, ImageDir: imageDir(t)})
	m, cmd := send(t, m, bKey)
	m, _ = pressKey(t, m, escape)
	m, raw := settle(t, m, cmd)
	if raw != "" || placeholderRows(m) != 0 {
		t.Fatalf("a late answer must not draw anything, wrote %q", raw)
	}
}

func TestImageViewer(t *testing.T) {
	tests := []struct {
		name  string
		caps  caps.Caps
		image string
	}{
		{"no kitty", caps.Caps{}, "a.png"},
		{"a format the terminal cannot draw", kittyCaps, "a.svg"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := imageDir(t)
			os.WriteFile(filepath.Join(dir, "a.svg"), []byte("<svg/>"), 0o600)
			v := &fakeViewer{}
			m := newImageTest(t, "![the pic]("+tc.image+")\n\nalpha.\n", Options{Caps: tc.caps, ImageDir: dir, ImageOpener: v.open})
			m, cmd := send(t, m, bKey)
			if cmd == nil {
				t.Fatal("opening should start the viewer")
			}
			m, raw := settle(t, m, cmd)
			if want := []string{filepath.Join(dir, tc.image)}; len(v.opened) != 1 || v.opened[0] != want[0] {
				t.Fatalf("viewer opened %v, want %v", v.opened, want)
			}
			if raw != "" || !strings.Contains(m.Render(), "opened in the viewer") {
				t.Errorf("wrote %q:\n%s", raw, m.Render())
			}
			m, _ = pressKey(t, m, space)
			if m.engine.Pos() != 0 && strings.Contains(m.Render(), "viewer") {
				t.Errorf("space should leave the block:\n%s", m.Render())
			}
		})
	}
}

func TestImageThatIsNotWhatItsNameSaysGoesToTheViewer(t *testing.T) {
	dir := imageDir(t)
	os.WriteFile(filepath.Join(dir, "photo.png"), []byte("<svg/>"), 0o600)
	v := &fakeViewer{}
	m := newImageTest(t, "![x](photo.png)\n\nalpha.\n", Options{Caps: kittyCaps, ImageDir: dir, ImageOpener: v.open})
	m, raw := pressKey(t, m, bKey)
	if raw != "" || len(v.opened) != 1 || !strings.Contains(m.Render(), "opened in the viewer") {
		t.Fatalf("want the viewer, wrote %q, opened %v:\n%s", raw, v.opened, m.Render())
	}
}

func TestImageViewerFailureIsShown(t *testing.T) {
	v := &fakeViewer{}
	m := newImageTest(t, imageText_, Options{ImageDir: imageDir(t), ImageOpener: v.open})
	m, _ = pressKey(t, m, bKey)
	m, _ = send(t, m, imageViewedMsg{at: 0, err: os.ErrNotExist})
	if got := m.Render(); !strings.Contains(got, "viewer failed") {
		t.Fatalf("want the failure shown:\n%s", got)
	}
}

func TestImageWithNothingToShowIt(t *testing.T) {
	m := newImageTest(t, imageText_, Options{ImageDir: imageDir(t)})
	m, raw := pressKey(t, m, bKey)
	got := m.Render()
	if raw != "" || !strings.Contains(got, "the pic  a.png") || !strings.Contains(got, "cannot draw images") {
		t.Fatalf("want the alt text and the path, wrote %q:\n%s", raw, got)
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("the plain path has no escapes:\n%q", got)
	}
}

func TestImageProblemsShowAnErrorBlock(t *testing.T) {
	dir := imageDir(t)
	os.WriteFile(filepath.Join(dir, "bad.png"), []byte("not a png"), 0o600)
	os.Mkdir(filepath.Join(dir, "folder.png"), 0o700)
	tests := []struct {
		name, src, want string
		viewerChecks    bool // the viewer is shown the file, so it judges the format
	}{
		{"missing", "gone.png", "no such file", true},
		{"corrupt", "bad.png", "not a format", false},
		{"directory", "folder.png", "not a file", true},
		{"remote", "https://example.test/a.png", "not fetched", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := &fakeViewer{}
			modes := []Options{{Caps: kittyCaps, ImageDir: dir}}
			if tc.viewerChecks {
				modes = append(modes, Options{ImageDir: dir, ImageOpener: v.open})
			}
			for _, o := range modes {
				m := newImageTest(t, "![x]("+tc.src+")\n\nalpha beta.\n", o)
				m, raw := pressKey(t, m, bKey)
				if got := strings.Join(strings.Fields(m.Render()), " "); raw != "" || !strings.Contains(got, "cannot show the image") || !strings.Contains(got, tc.want) {
					t.Fatalf("wrote %q, want an error with %q:\n%s", raw, tc.want, got)
				}
				m, _ = pressKey(t, m, space)
				if m.engine.Pos() != 0 && strings.Contains(m.Render(), "cannot show") {
					t.Errorf("the reader should go on past the block:\n%s", m.Render())
				}
			}
			if len(v.opened) != 0 {
				t.Errorf("the viewer must not start for %v", v.opened)
			}
		})
	}
}

func TestImageWithoutADirectory(t *testing.T) {
	m := newImageTest(t, imageText_, Options{Caps: kittyCaps})
	m, _ = pressKey(t, m, bKey)
	if got := m.Render(); !strings.Contains(got, "no directory") {
		t.Fatalf("want an error block:\n%s", got)
	}
}

func TestDiagramShowsItsSourceWithANote(t *testing.T) {
	tests := []struct{ lang, tool string }{{"mermaid", "mmdc"}, {"plantuml", "plantuml"}, {"dot", "graphviz"}}
	for _, tc := range tests {
		t.Run(tc.lang, func(t *testing.T) {
			m := newImageTest(t, "```"+tc.lang+"\ngraph TD\n  A-->B\n```\n\nalpha.\n", Options{})
			if got := m.Render(); !strings.Contains(got, "[diagram - b to view]") || strings.Contains(got, "A-->B") {
				t.Fatalf("the placeholder names the block, not its source:\n%s", got)
			}
			m, _ = pressKey(t, m, bKey)
			got := m.Render()
			for _, want := range []string{"not drawn", tc.tool, "graph TD", "  A-->B"} {
				if !strings.Contains(got, want) {
					t.Errorf("want %q:\n%s", want, got)
				}
			}
		})
	}
}

func TestLongDiagramScrollsBelowItsNote(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 40; i++ {
		src.WriteString("node" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + " --> x\n")
	}
	m := newImageTest(t, "```mermaid\n"+src.String()+"```\n", Options{})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 10})
	m, _ = pressKey(t, m, bKey)
	for i := 0; i < 60; i++ {
		m, _ = pressKey(t, m, press('j'))
	}
	got := m.Render()
	if !strings.Contains(got, "not drawn") || !strings.Contains(got, "nodenb") {
		t.Fatalf("the note stays and the last line is reachable:\n%s", got)
	}
}

func TestImageOfABookIsFoundByTheResolver(t *testing.T) {
	dir := imageDir(t)
	var asked []string
	resolve := func(src string) (string, error) {
		asked = append(asked, src)
		return filepath.Join(dir, "a.png"), nil
	}
	m := newImageTest(t, "![the pic](epub:OEBPS/img/a.png)\n\nalpha.\n", Options{Color: true, Caps: kittyCaps, ImageResolver: resolve})
	if len(asked) != 0 {
		t.Fatalf("the image was looked for before it was opened: %v", asked)
	}
	m, raw := pressKey(t, m, bKey)
	if !strings.Contains(raw, "a=p,U=1,i=1,") || placeholderRows(m) < 5 {
		t.Fatalf("want the image drawn, wrote %q:\n%s", raw, m.Render())
	}
	if len(asked) != 1 || asked[0] != "epub:OEBPS/img/a.png" {
		t.Errorf("resolver asked for %v", asked)
	}
}

func TestImageOfABookWithoutAResolverShowsItsAltText(t *testing.T) {
	m := newImageTest(t, "![the pic](epub:OEBPS/img/a.png)\n\nalpha.\n", Options{Caps: kittyCaps})
	m, raw := pressKey(t, m, bKey)
	got := m.Render()
	if raw != "" || !strings.Contains(got, "the pic") || strings.Contains(got, "epub:") || strings.Contains(got, "error") {
		t.Fatalf("want the alt text alone, wrote %q:\n%s", raw, got)
	}
}

func TestImageOfABookThatCannotBeExtractedShowsWhy(t *testing.T) {
	resolve := func(string) (string, error) { return "", errors.New("image is larger than 32 MiB") }
	m := newImageTest(t, "![the pic](epub:OEBPS/img/a.png)\n\nalpha.\n", Options{Caps: kittyCaps, ImageResolver: resolve})
	m, _ = pressKey(t, m, bKey)
	if got := m.Render(); !strings.Contains(got, "larger than 32 MiB") {
		t.Fatalf("want the failure shown:\n%s", got)
	}
}
