package explorer

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"pgregory.net/rapid"
)

func mapFS(paths ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for _, p := range paths {
		m[p] = &fstest.MapFile{Data: []byte("some words here\n")}
	}
	return m
}

func found(r Result) string {
	var out []string
	for _, m := range r.Matches {
		out = append(out, m.Path)
	}
	return strings.Join(out, " ")
}

func TestFindRanking(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		query string
		want  string
	}{
		{"prefix beats middle", []string{"a/xreadme.md", "b/readme.md"}, "read", "b/readme.md a/xreadme.md"},
		{"word boundary beats scattered", []string{"mynotes.md", "my-notes.md", "m_y_n_o_t_e_s.md"}, "notes", "my-notes.md mynotes.md m_y_n_o_t_e_s.md"},
		{"consecutive beats gapped", []string{"r_e_a_d.md", "read.md"}, "read", "read.md r_e_a_d.md"},
		{"shallower wins a tie", []string{"x/y/plan.md", "plan.md", "x/plan.md"}, "plan", "plan.md x/plan.md x/y/plan.md"},
		{"alphabetical last", []string{"b/n.md", "a/n.md"}, "n", "a/n.md b/n.md"},
		{"case-insensitive", []string{"README.md"}, "readme", "README.md"},
		{"subsequence", []string{"project-notes.md", "other.md"}, "pjn", "project-notes.md"},
		{"a letter with accents", []string{"résumé.md", "resume.md"}, "résumé", "résumé.md"},
		{"bytes of different letters are not a letter", []string{"ã©.md"}, "é", ""},
		{"a letter beyond ASCII among others", []string{"日本語-ノート.md"}, "ノート", "日本語-ノート.md"},
		{"upper case beyond ASCII", []string{"ÉCOLE.md"}, "école", "ÉCOLE.md"},
		{"no match", []string{"a.md", "b.md"}, "zzz", ""},
		{"empty query finds nothing", []string{"a.md"}, "", ""},
		{"matches the name, not the folder path", []string{"notes/a.md"}, "notes", "notes"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := found(Find(context.Background(), mapFS(tc.files...), tc.query, ShowAll)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func deep(n int, name string) string {
	return strings.Repeat("d/", n) + name
}

func TestFindDepthCap(t *testing.T) {
	fsys := mapFS(deep(MaxFindDepth, "at.md"), deep(MaxFindDepth+1, "past.md"), "top.md")
	r := Find(context.Background(), fsys, "md", ShowAll)
	if got := found(r); !strings.Contains(got, "at.md") || strings.Contains(got, "past.md") {
		t.Errorf("got %q: want the file at the cap and not the one below it", got)
	}
}

func TestFindSkipsHiddenIgnoredAndOthers(t *testing.T) {
	fsys := mapFS(
		"keep/note.md", ".git/note.md", "keep/.hid/note.md", ".note.md",
		"node_modules/pkg/note.md", "vendor/note.md", "build/note.md",
		"src/dist/note.md", "out/note.md", "work/note.md", "deep/gen/note.md", "anchored/note.md", "src/anchored/note.md",
	)
	fsys[".gitignore"] = &fstest.MapFile{Data: []byte("# comment\n\nout\n/work/\n*.log\n!keep\n/deep/gen\nanchored/\n")}
	got := found(Find(context.Background(), fsys, "note", ShowAll))
	for _, want := range []string{"keep/note.md", "deep/gen/note.md"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	for _, bad := range []string{".git/", ".hid/", ".note", "node_modules", "vendor", "build/", "dist", "out/", "work/", "src/anchored"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q should skip %q", got, bad)
		}
	}
	// A pattern the finder cannot read exactly is not guessed at: a path
	// pattern or a glob leaves the folder listed.
	if !strings.Contains(got, "deep/gen/note.md") {
		t.Errorf("a path pattern must not hide a folder: %q", got)
	}
}

func TestFindHonoursShowAndKind(t *testing.T) {
	fsys := fstest.MapFS{
		"n.md":  {Data: []byte("# hi\n")},
		"n.txt": {Data: []byte("hi\n")},
		"n.bin": {Data: []byte("a\x00b")},
	}
	for show, want := range map[Show]string{ShowSupported: "n.md", ShowText: "n.md n.txt", ShowAll: "n.md n.bin n.txt"} {
		if got := found(Find(context.Background(), fsys, "n", show)); got != want {
			t.Errorf("%v: got %q, want %q", show, got, want)
		}
	}
}

func TestFindFindsFoldersByName(t *testing.T) {
	r := Find(context.Background(), mapFS("notes/a.md"), "notes", ShowText)
	if len(r.Matches) != 1 || !r.Matches[0].Dir || r.Matches[0].Path != "notes" {
		t.Errorf("got %+v, want the folder notes", r.Matches)
	}
}

func TestFindLimitsResults(t *testing.T) {
	var paths []string
	for i := range MaxFindResults + 50 {
		paths = append(paths, "f"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676))+".md")
	}
	r := Find(context.Background(), mapFS(paths...), "f", ShowAll)
	if len(r.Matches) != MaxFindResults || !r.Truncated {
		t.Errorf("got %d matches, truncated %v", len(r.Matches), r.Truncated)
	}
}

func TestFindStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := Find(ctx, mapFS("a.md", "b/a.md"), "a", ShowAll); len(r.Matches) != 0 {
		t.Errorf("a cancelled search found %q", found(r))
	}
}

// Only the best names are read, so a tree of many files that fit does not
// have every one opened.
func TestFindReadsNoMoreFilesThanItReturns(t *testing.T) {
	fsys := &countingFS{MapFS: mapFS()}
	for i := range 3 * MaxFindResults {
		fsys.MapFS[fmt.Sprintf("a%04d.md", i)] = &fstest.MapFile{Data: []byte("words")}
	}
	if r := Find(context.Background(), fsys, "a", ShowAll); len(r.Matches) != MaxFindResults || !r.Truncated {
		t.Fatalf("%d matches, truncated %v", len(r.Matches), r.Truncated)
	}
	if fsys.opened > MaxFindResults+1 {
		t.Errorf("%d files opened for %d results", fsys.opened, MaxFindResults)
	}
}

type countingFS struct {
	fstest.MapFS
	opened int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	if strings.HasSuffix(name, ".md") {
		c.opened++
	}
	return c.MapFS.Open(name)
}

func TestPropFindResultsMatchTheQuery(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		names := rapid.SliceOfN(rapid.StringMatching(`[a-c_.-]{1,6}\.md`), 0, 12).Draw(t, "names")
		query := rapid.StringMatching(`[a-c]{1,3}`).Draw(t, "query")
		fsys := mapFS(names...)
		r := Find(context.Background(), fsys, query, ShowAll)
		for _, m := range r.Matches {
			if _, ok := score([]rune(strings.ToLower(m.Name)), []rune(query)); !ok {
				t.Fatalf("%q does not match %q", m.Name, query)
			}
		}
		again := Find(context.Background(), fsys, query, ShowAll)
		if found(r) != found(again) {
			t.Fatalf("order not stable: %q then %q", found(r), found(again))
		}
	})
}
