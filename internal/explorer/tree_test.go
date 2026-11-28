package explorer

import (
	"github.com/charlesrobsampson/osmo/internal/epubtest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// fixture writes files (name -> content) under a fresh directory; a name
// ending in / is an empty directory.
func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

var mixed = map[string]string{
	"b.md":            "# B\n\nwords\n",
	"a.txt":           "some words\n",
	"data.json":       `{"a": 1}`,
	"blob.bin":        "ab\x00cd",
	"empty.txt":       "",
	".hidden.md":      "secret",
	"docs/z.md":       "deep words",
	"docs/y.pdf":      "not really a pdf",
	"docs/inner/x.md": "x",
	"vacant/":         "",
}

func names(rows []Row) string {
	var out []string
	for _, r := range rows {
		n := strings.Repeat("-", r.Depth) + r.Name
		if r.Dir {
			n += "/"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func TestListingForEachShow(t *testing.T) {
	root := fixture(t, mixed)
	tests := []struct {
		show Show
		want string
	}{
		{ShowSupported, "docs/ vacant/ b.md"},
		{ShowText, "docs/ vacant/ a.txt b.md data.json empty.txt"},
		{ShowAll, "docs/ vacant/ a.txt b.md blob.bin data.json empty.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.show.String(), func(t *testing.T) {
			tree := New(os.DirFS(root), tt.show)
			if got := names(tree.Rows()); got != tt.want {
				t.Errorf("rows %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExpandAndCollapse(t *testing.T) {
	tree := New(os.DirFS(fixture(t, mixed)), ShowAll)
	steps := []struct {
		do   func()
		want string
	}{
		{tree.Expand, "docs/ -inner/ -y.pdf -z.md vacant/"},
		{func() { tree.Move(1); tree.Expand() }, "docs/ -inner/ --x.md -y.pdf -z.md vacant/"},
		{func() { tree.Move(1); tree.Collapse() }, "docs/ -inner/ --x.md -y.pdf -z.md vacant/"}, // from a file: up to inner
		{tree.Collapse, "docs/ -inner/ -y.pdf -z.md vacant/"},
		{tree.Collapse, "docs/ -inner/ -y.pdf -z.md vacant/"}, // closed: up to docs
		{tree.Collapse, "docs/ vacant/"},
	}
	for i, s := range steps {
		s.do()
		if got := strings.Join(strings.Fields(names(tree.Rows())), " "); !strings.HasPrefix(got, s.want) {
			t.Fatalf("step %d: rows %q, want %q first", i, got, s.want)
		}
	}
	if r, _ := tree.Selected(); r.Name != "docs" {
		t.Errorf("selected %q, want docs", r.Name)
	}
}

func TestCursorStaysInRange(t *testing.T) {
	tree := New(os.DirFS(fixture(t, mixed)), ShowText)
	tree.Move(-5)
	if tree.Cursor() != 0 {
		t.Errorf("cursor %d after moving up past the top", tree.Cursor())
	}
	tree.Move(100)
	if tree.Cursor() != len(tree.Rows())-1 {
		t.Errorf("cursor %d after moving down past the end", tree.Cursor())
	}
}

func TestCycleShowKeepsTheSelectedFile(t *testing.T) {
	tree := New(os.DirFS(fixture(t, mixed)), ShowText)
	for r, _ := tree.Selected(); r.Name != "b.md"; r, _ = tree.Selected() {
		tree.Move(1)
	}
	tree.CycleShow() // all
	tree.CycleShow() // supported
	if r, _ := tree.Selected(); r.Name != "b.md" {
		t.Errorf("selected %q after cycling, want b.md", r.Name)
	}
	if tree.Show() != ShowSupported {
		t.Errorf("show %v, want supported", tree.Show())
	}
}

func TestCycleMovesOffAFileThatGoesAway(t *testing.T) {
	tree := New(os.DirFS(fixture(t, mixed)), ShowAll)
	for r, _ := tree.Selected(); r.Name != "blob.bin"; r, _ = tree.Selected() {
		tree.Move(1)
	}
	tree.CycleShow() // supported: blob.bin is gone
	if _, ok := tree.Selected(); !ok {
		t.Fatal("nothing selected")
	}
	if tree.Cursor() >= len(tree.Rows()) {
		t.Errorf("cursor %d beyond %d rows", tree.Cursor(), len(tree.Rows()))
	}
}

func TestUnreadableDirectoryShowsAnError(t *testing.T) {
	root := fixture(t, map[string]string{"locked/inside.md": "x", "a.md": "words"})
	if err := os.Chmod(filepath.Join(root, "locked"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Join(root, "locked"), 0o755) })
	if _, err := os.ReadDir(filepath.Join(root, "locked")); err == nil {
		t.Skip("directory permissions are not enforced here (running as root)")
	}
	tree := New(os.DirFS(root), ShowText)
	tree.Expand()
	rows := tree.Rows()
	if rows[0].Err == "" {
		t.Errorf("locked directory has no error: %+v", rows[0])
	}
	if len(rows) != 2 {
		t.Errorf("%d rows, want locked and a.md", len(rows))
	}
}

func TestEmptyAndMissingRoot(t *testing.T) {
	for _, root := range []string{t.TempDir(), filepath.Join(t.TempDir(), "gone")} {
		tree := New(os.DirFS(root), ShowText)
		if len(tree.Rows()) != 0 {
			t.Errorf("rows for %s: %v", root, tree.Rows())
		}
		if _, ok := tree.Selected(); ok {
			t.Error("a selection in an empty tree")
		}
		tree.Move(1)
		tree.Expand()
		tree.Collapse()
	}
}

func TestSymlinks(t *testing.T) {
	root := fixture(t, map[string]string{"real.md": "words", "sub/inside.md": "x"})
	if err := os.Symlink("real.md", filepath.Join(root, "link.md")); err != nil {
		t.Skip("no symlinks here")
	}
	os.Symlink("sub", filepath.Join(root, "linkdir"))
	os.Symlink("nowhere", filepath.Join(root, "dangling.md"))
	if got, want := names(New(os.DirFS(root), ShowText).Rows()), "sub/ link.md real.md"; got != want {
		t.Errorf("rows %q, want %q", got, want)
	}
}

func TestTreeListsAnyFileSystem(t *testing.T) {
	fsys := fstest.MapFS{
		"a.md":       {Data: []byte("# A")},
		"b.bin":      {Data: []byte("x\x00y")},
		"sub/c.txt":  {Data: []byte("words")},
		"sub/.d.txt": {Data: []byte("hidden")},
	}
	tree := New(fsys, ShowAll)
	tree.Expand() // sub/
	if got, want := names(tree.Rows()), "sub/ -c.txt a.md b.bin"; got != want {
		t.Errorf("rows %q, want %q", got, want)
	}
	if r, _ := tree.Selected(); r.Path != "sub" {
		t.Errorf("path %q, want sub", r.Path)
	}
}

func TestRerootKeepsTheOldRootOpenAndSelected(t *testing.T) {
	parent := fixture(t, map[string]string{
		"top/docs/inner/x.md": "x",
		"top/a.md":            "a",
		"top/docs/b.md":       "b",
		"other/o.md":          "o",
		"zed.md":              "z",
	})
	root := filepath.Join(parent, "top")
	tree := New(os.DirFS(root), ShowText)
	tree.Move(100)
	tree.Move(-100)
	tree.Expand() // docs
	tree.SetFilter("")
	tree.Reroot(os.DirFS(parent), "top")
	if got, want := names(tree.Rows()), "other/ top/ -docs/ --inner/ --b.md -a.md zed.md"; got != want {
		t.Errorf("rows %q, want %q", got, want)
	}
	if r, _ := tree.Selected(); r.Name != "top" || !r.Expanded {
		t.Errorf("selected %+v, want the open old root", r)
	}
}

func TestRerootKeepsShowAndFilter(t *testing.T) {
	parent := fixture(t, map[string]string{"top/notes.md": "n", "top/skip.md": "s", "top/blob.bin": "a\x00b", "notes.md": "n"})
	tree := New(os.DirFS(filepath.Join(parent, "top")), ShowAll)
	tree.SetFilter("NOTES")
	tree.Reroot(os.DirFS(parent), "top")
	if tree.Show() != ShowAll || tree.Filter() != "notes" {
		t.Errorf("show %v filter %q", tree.Show(), tree.Filter())
	}
	if got, want := names(tree.Rows()), "top/ -notes.md notes.md"; got != want {
		t.Errorf("rows %q, want %q", got, want)
	}
}

func TestParentRowIsFirstSurvivesFilterAndDoesNotExpand(t *testing.T) {
	root := fixture(t, map[string]string{"a.md": "a", "b.md": "b"})
	tree := New(os.DirFS(root), ShowText)
	tree.SetParentRow(true)
	tree.SetFilter("b")
	if got := names(tree.Rows()); got != "../ b.md" {
		t.Errorf("rows %q", got)
	}
	tree.Move(-5)
	tree.Expand()
	tree.Collapse()
	if got := names(tree.Rows()); got != "../ b.md" {
		t.Errorf("after expand and collapse on the parent row: %q", got)
	}
	tree.SetParentRow(false)
	if got := names(tree.Rows()); got != "b.md" {
		t.Errorf("rows %q", got)
	}
}

func TestExpandOnAnOpenFolderMovesIn(t *testing.T) {
	root := fixture(t, map[string]string{"docs/z.md": "z", "vacant/": ""})
	tree := New(os.DirFS(root), ShowText)
	tree.Expand()
	tree.Expand()
	if r, _ := tree.Selected(); r.Name != "z.md" {
		t.Errorf("selected %q, want z.md", r.Name)
	}
	tree.Move(1)
	tree.Expand() // an empty folder: opens, nothing to move into
	tree.Expand()
	if r, _ := tree.Selected(); r.Name != "vacant" {
		t.Errorf("selected %q, want vacant", r.Name)
	}
}

func TestRerootWithoutTheOldRootListedStartsAtTheTop(t *testing.T) {
	parent := fixture(t, map[string]string{"top/a.txt": "a", "top/z.txt": "z", "a.txt": "a", "b.txt": "b"})
	tree := New(os.DirFS(filepath.Join(parent, "top")), ShowText)
	tree.SetFilter(".txt")
	tree.Move(1)
	tree.SetFilter("b") // hides top/ in the parent
	tree.Reroot(os.DirFS(parent), "top")
	if r, _ := tree.Selected(); r.Name != "b.txt" {
		t.Errorf("selected %q, want the first row", r.Name)
	}
}

func TestBooksAreListedWithMarkdown(t *testing.T) {
	book := string(epubtest.Sample(t))
	root := fixture(t, map[string]string{
		"b.md": "words", "a.txt": "words", "book.epub": book, "renamed": book, "fake.epub": "not a zip", "mail.zip": "PK\x03\x04 not a book",
	})
	tests := []struct {
		show Show
		want string
	}{
		{ShowSupported, "b.md book.epub renamed"},
		{ShowText, "a.txt b.md book.epub renamed"},
		{ShowAll, "a.txt b.md book.epub fake.epub mail.zip renamed"},
	}
	for _, tt := range tests {
		t.Run(tt.show.String(), func(t *testing.T) {
			if got := names(New(os.DirFS(root), tt.show).Rows()); got != tt.want {
				t.Errorf("rows %q, want %q", got, tt.want)
			}
		})
	}
}
