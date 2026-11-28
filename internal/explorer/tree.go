package explorer

import (
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/charlesrobsampson/osmo/doc"
)

// Entry is a file or directory in the tree.
type Entry struct {
	Path string // slash-separated, under the tree's root
	Name string
	Dir  bool
	Kind doc.Kind // of a file
	Size int64
}

// Row is an entry as listed.
type Row struct {
	Entry
	Depth    int
	Expanded bool
	Err      string // why an open directory could not be read
}

// ParentPath is the path of the row that goes up a folder.
const ParentPath = ".."

// Tree lists the files under a directory, a level at a time as directories
// are opened. Dot files are left out, and so are symlinked directories, which
// could loop.
type Tree struct {
	fsys   fs.FS
	show   Show
	open   map[string]bool
	read   map[string]listing
	rows   []Row
	cursor int
	filter string // lower case
	parent bool   // lists a ".." row first
}

type listing struct {
	entries []Entry
	err     string
}

// New lists the files in fsys, rooted at the directory to start from, with
// the ones show lets through.
func New(fsys fs.FS, show Show) *Tree {
	t := &Tree{fsys: fsys, show: show, open: map[string]bool{}, read: map[string]listing{}}
	t.rebuild()
	return t
}

func (t *Tree) Rows() []Row { return t.rows }
func (t *Tree) Cursor() int { return t.cursor }
func (t *Tree) Show() Show  { return t.show }

// FS is the file system the tree lists, for reading the files in it.
func (t *Tree) FS() fs.FS { return t.fsys }

// Selected is the row under the cursor; ok is false when there are none.
func (t *Tree) Selected() (Row, bool) {
	if t.cursor >= len(t.rows) {
		return Row{}, false
	}
	return t.rows[t.cursor], true
}

// Move moves the cursor by d rows and stops at the ends.
func (t *Tree) Move(d int) {
	t.cursor = max(0, min(t.cursor+d, len(t.rows)-1))
}

// Expand opens the directory under the cursor, or when it is open already
// moves into it.
func (t *Tree) Expand() {
	r, ok := t.Selected()
	switch {
	case !ok || !r.Dir || r.Path == ParentPath:
	case !r.Expanded:
		t.open[r.Path] = true
		t.rebuild()
	case t.cursor+1 < len(t.rows) && t.rows[t.cursor+1].Depth > r.Depth:
		t.cursor++
	}
}

// SetParentRow lists a ".." row above the rest, which a filter never hides.
func (t *Tree) SetParentRow(on bool) {
	t.parent = on
	t.rebuild()
}

// Reroot lists fsys, the folder above the current one, in its place. child is
// the name the current folder has there: it is opened, with everything that
// was open below it, and the cursor goes to it. The show state and the filter
// are kept.
func (t *Tree) Reroot(fsys fs.FS, child string) {
	open := map[string]bool{child: true}
	for p, on := range t.open {
		if on {
			open[path.Join(child, p)] = true
		}
	}
	t.fsys, t.open, t.read, t.rows, t.cursor = fsys, open, map[string]listing{}, nil, 0
	t.rebuild()
	if i := slices.IndexFunc(t.rows, func(r Row) bool { return r.Path == child }); i >= 0 {
		t.cursor = i
	}
}

// Collapse closes the directory under the cursor, or when there is none to
// close moves up to the directory that holds the row.
func (t *Tree) Collapse() {
	r, ok := t.Selected()
	switch {
	case !ok:
	case r.Dir && r.Expanded:
		t.open[r.Path] = false
		t.rebuild()
	case r.Depth > 0:
		for i := t.cursor - 1; i >= 0; i-- {
			if t.rows[i].Depth < r.Depth {
				t.cursor = i
				return
			}
		}
	}
}

// Filter is the text the listed names are cut down to, as it was given.
func (t *Tree) Filter() string { return t.filter }

// SetFilter lists only the rows whose name holds text, in any case, and the
// folders above them, so each is seen where it is. Only the rows that are
// listed are looked at, not the folders that are shut. Empty text lists all.
func (t *Tree) SetFilter(text string) {
	t.filter = strings.ToLower(text)
	t.rebuild()
}

// Reveal clears the filter, opens the folders above the entry at p (and the
// entry itself when it is a folder) and puts the cursor on it. A path the
// tree does not list leaves the cursor where it is.
func (t *Tree) Reveal(p string, dir bool) {
	t.filter = ""
	for d := path.Dir(p); d != "."; d = path.Dir(d) {
		t.open[d] = true
	}
	if dir {
		t.open[p] = true
	}
	t.rebuild()
	if i := slices.IndexFunc(t.rows, func(r Row) bool { return r.Path == p }); i >= 0 {
		t.cursor = i
	}
	t.cursor = max(0, min(t.cursor, len(t.rows)-1))
}

// CycleShow moves to the next show state, keeping the cursor on the same row
// when it is still listed.
func (t *Tree) CycleShow() {
	t.show = t.show.Next()
	t.rebuild()
}

// rebuild lists the open directories again for the current show state and
// puts the cursor back on the row it was on, or the nearest one.
func (t *Tree) rebuild() {
	var path string
	if r, ok := t.Selected(); ok {
		path = r.Path
	}
	t.rows = t.rows[:0]
	t.list(".", 0)
	t.applyFilter()
	if t.parent {
		t.rows = slices.Insert(t.rows, 0, Row{Entry: Entry{Path: ParentPath, Name: "..", Dir: true}})
	}
	if i := slices.IndexFunc(t.rows, func(r Row) bool { return r.Path == path }); i >= 0 {
		t.cursor = i
	}
	t.cursor = max(0, min(t.cursor, len(t.rows)-1))
}

func (t *Tree) applyFilter() {
	if t.filter == "" {
		return
	}
	keep := make([]bool, len(t.rows))
	for i := len(t.rows) - 1; i >= 0; i-- {
		keep[i] = keep[i] || strings.Contains(strings.ToLower(t.rows[i].Name), t.filter)
		if !keep[i] {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if t.rows[j].Depth < t.rows[i].Depth {
				keep[j] = true
				break
			}
		}
	}
	rows := t.rows[:0]
	for i, r := range t.rows {
		if keep[i] {
			rows = append(rows, r)
		}
	}
	t.rows = rows
}

func (t *Tree) list(dir string, depth int) {
	for _, e := range t.readOf(dir).entries {
		if !e.Dir && !t.show.Includes(e.Kind) {
			continue
		}
		row := Row{Entry: e, Depth: depth, Expanded: e.Dir && t.open[e.Path]}
		if row.Expanded {
			row.Err = t.readOf(e.Path).err
		}
		t.rows = append(t.rows, row)
		if row.Expanded {
			t.list(e.Path, depth+1)
		}
	}
}

func (t *Tree) readOf(dir string) listing {
	l, ok := t.read[dir]
	if !ok {
		l = readDir(t.fsys, dir)
		t.read[dir] = l
	}
	return l
}

// readDir reads one directory and tells each file apart by its first bytes.
// A file that cannot be read is left out: one bad entry must not hide the rest.
func readDir(fsys fs.FS, dir string) listing {
	des, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return listing{err: "cannot read directory"}
	}
	var entries []Entry
	for _, de := range des {
		if e, ok := entryOf(fsys, dir, de); ok {
			entries = append(entries, e)
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return listing{entries: entries}
}

// entryOf describes one directory entry; ok is false for what the tree never
// lists: dot files, symlinked directories, and files that are not regular or
// cannot be read.
func entryOf(fsys fs.FS, dir string, de fs.DirEntry) (Entry, bool) {
	name := de.Name()
	if strings.HasPrefix(name, ".") {
		return Entry{}, false
	}
	p := path.Join(dir, name)
	// Stat follows a symlink; a FIFO or device is never opened, as that can block.
	info, err := fs.Stat(fsys, p)
	if err != nil || (info.IsDir() && de.Type()&fs.ModeSymlink != 0) {
		return Entry{}, false
	}
	e := Entry{Path: p, Name: name, Dir: info.IsDir(), Size: info.Size()}
	if !e.Dir {
		if !info.Mode().IsRegular() {
			return Entry{}, false
		}
		head, err := sniff(fsys, p)
		if err != nil {
			return Entry{}, false
		}
		e.Kind = doc.Detect(name, info.Size(), head)
	}
	return e, true
}

func sniff(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, doc.SniffBytes)
	n, err := io.ReadFull(f, head)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		err = nil
	}
	return head[:n], err
}
