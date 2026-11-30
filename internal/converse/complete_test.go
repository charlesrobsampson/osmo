package converse

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"pgregory.net/rapid"
)

func TestSlashListsWhatTheAgentHasExceptTerminalOnlyCommands(t *testing.T) {
	info := Info{SlashCommands: []string{"compact", "color", "review", "pdf"}, Skills: []string{"pdf", "commit"},
		TerminalCommands: []string{"color"}}
	tests := []struct {
		prefix string
		want   []string
	}{
		{"", []string{"/commit", "/compact", "/pdf", "/review"}},
		{"/", []string{"/commit", "/compact", "/pdf", "/review"}},
		{"/co", []string{"/commit", "/compact"}},
		{"co", []string{"/commit", "/compact"}},
		{"/col", nil},
		{"/x", nil},
	}
	for _, tt := range tests {
		if got := Slash(info, tt.prefix); !slices.Equal(got, tt.want) {
			t.Errorf("Slash(%q) = %v, want %v", tt.prefix, got, tt.want)
		}
	}
}

func TestFilesCompletesPathsFromTheRoot(t *testing.T) {
	fsys := fstest.MapFS{
		"main.go": {}, "my file.txt": {}, "README.md": {}, "src/app.go": {}, "src/app_test.go": {}, "src/util/u.go": {}, ".env": {}, ".git/HEAD": {},
	}
	tests := []struct {
		name, prefix string
		limit        int
		want         []string
	}{
		{"everything at the root, no hidden, no names with spaces", "", 100, []string{"README.md", "main.go", "src/"}},
		{"a name with a space is not offered", "my", 100, nil},
		{"a name start", "ma", 100, []string{"main.go"}},
		{"a folder gets a slash", "sr", 100, []string{"src/"}},
		{"inside a folder", "src/a", 100, []string{"src/app.go", "src/app_test.go"}},
		{"the at sign is kept", "@src/", 100, []string{"@src/app.go", "@src/app_test.go", "@src/util/"}},
		{"a dot asks for hidden", ".", 100, []string{".env", ".git/"}},
		{"no match", "nope", 100, nil},
		{"no such folder", "nope/x", 100, nil},
		{"limit", "src/", 2, []string{"src/app.go", "src/app_test.go"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Files(fsys, tt.prefix, tt.limit); !slices.Equal(got, tt.want) {
				t.Errorf("Files(%q) = %v, want %v", tt.prefix, got, tt.want)
			}
		})
	}
}

func TestCompletionProperties(t *testing.T) {
	name := rapid.StringMatching(`[a-z-]{1,6}`)
	t.Run("slash", rapid.MakeCheck(func(t *rapid.T) {
		info := Info{SlashCommands: rapid.SliceOf(name).Draw(t, "commands"), Skills: rapid.SliceOf(name).Draw(t, "skills"),
			TerminalCommands: rapid.SliceOf(name).Draw(t, "terminal")}
		prefix := rapid.StringMatching(`/?[a-z-]{0,3}`).Draw(t, "prefix")
		got := Slash(info, prefix)
		if !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
			t.Fatalf("not sorted and unique: %v", got)
		}
		for _, c := range got {
			if !strings.HasPrefix(c, "/"+strings.TrimPrefix(prefix, "/")) || slices.Contains(info.TerminalCommands, c[1:]) {
				t.Fatalf("candidate %q does not fit prefix %q", c, prefix)
			}
		}
	}))
	t.Run("files", rapid.MakeCheck(func(t *rapid.T) {
		fsys := fstest.MapFS{}
		for _, p := range rapid.SliceOf(rapid.StringMatching(`([a-c]{1,2}/){0,2}[a-c.]{1,3}`)).Draw(t, "paths") {
			fsys[p] = &fstest.MapFile{}
		}
		prefix := rapid.StringMatching(`@?([a-c]{1,2}/){0,2}[a-c.]{0,2}`).Draw(t, "prefix")
		limit := rapid.IntRange(1, 5).Draw(t, "limit")
		got := Files(fsys, prefix, limit)
		if len(got) > limit || !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
			t.Fatalf("limit %d, got %v", limit, got)
		}
		for _, c := range got {
			if !strings.HasPrefix(c, prefix) {
				t.Fatalf("candidate %q does not fit prefix %q", c, prefix)
			}
		}
	}))
}
