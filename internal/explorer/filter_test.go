package explorer

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestFilterCutsTheListedRows(t *testing.T) {
	fsys := fstest.MapFS{
		"alpha.md":         {Data: []byte("a")},
		"Beta.md":          {Data: []byte("b")},
		"docs/gamma.md":    {Data: []byte("g")},
		"docs/alpha2.md":   {Data: []byte("a")},
		"docs/sub/zeta.md": {Data: []byte("z")},
		"other/delta.md":   {Data: []byte("d")},
	}
	tests := []struct {
		name   string
		open   []string // folders opened first, by moving to them
		filter string
		want   string
	}{
		{"no filter", nil, "", "docs/ other/ Beta.md alpha.md"},
		{"matches a name", nil, "alp", "alpha.md"},
		{"any case", nil, "BETA", "Beta.md"},
		{"matches a folder", nil, "doc", "docs/"},
		{"keeps the folder above a match", []string{"docs"}, "gamma", "docs/ -gamma.md"},
		{"keeps every level above a match", []string{"docs", "sub"}, "zeta", "docs/ -sub/ --zeta.md"},
		{"a shut folder is not looked into", nil, "gamma", ""},
		{"nothing matches", nil, "qqq", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree := New(fsys, ShowAll)
			for _, dir := range tc.open {
				for i, r := range tree.Rows() {
					if r.Name == dir {
						tree.Move(i - tree.Cursor())
						tree.Expand()
					}
				}
			}
			tree.SetFilter(tc.filter)
			if got := strings.Join(strings.Fields(names(tree.Rows())), " "); got != tc.want {
				t.Errorf("rows %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFilterKeepsTheCursorOnItsRow(t *testing.T) {
	tree := New(fstest.MapFS{"a.md": {Data: []byte("a")}, "b.md": {Data: []byte("b")}, "bb.md": {Data: []byte("b")}}, ShowAll)
	tree.Move(2)
	tree.SetFilter("b")
	if r, _ := tree.Selected(); r.Name != "bb.md" {
		t.Errorf("selected %q, want bb.md", r.Name)
	}
	tree.SetFilter("")
	if r, _ := tree.Selected(); r.Name != "bb.md" || len(tree.Rows()) != 3 {
		t.Errorf("after clearing: selected %q of %d rows", r.Name, len(tree.Rows()))
	}
	tree.SetFilter("zzz")
	if _, ok := tree.Selected(); ok || tree.Cursor() != 0 {
		t.Errorf("an empty list must have no selection, cursor %d", tree.Cursor())
	}
}

func TestRevealOpensTheWayToAnEntry(t *testing.T) {
	fsys := fstest.MapFS{
		"top.md":             {Data: []byte("t")},
		"docs/sub/deep.md":   {Data: []byte("d")},
		"docs/sub/more/x.md": {Data: []byte("x")},
	}
	tests := []struct {
		name   string
		p      string
		dir    bool
		filter string
		want   string
		on     string
	}{
		{"a file deep down", "docs/sub/deep.md", false, "", "docs/ -sub/ --more/ --deep.md top.md", "deep.md"},
		{"a folder opens too", "docs/sub", true, "", "docs/ -sub/ --more/ --deep.md top.md", "sub"},
		{"the filter is cleared", "top.md", false, "zzz", "docs/ top.md", "top.md"},
		{"a path that is not there", "gone/x.md", false, "", "docs/ top.md", "docs"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree := New(fsys, ShowAll)
			tree.SetFilter(tc.filter)
			tree.Reveal(tc.p, tc.dir)
			if got := strings.Join(strings.Fields(names(tree.Rows())), " "); got != tc.want {
				t.Errorf("rows %q, want %q", got, tc.want)
			}
			if r, _ := tree.Selected(); r.Name != tc.on {
				t.Errorf("on %q, want %q", r.Name, tc.on)
			}
		})
	}
}
