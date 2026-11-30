package converse

import (
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// MaxFileCandidates is the most files Files lists.
const MaxFileCandidates = 200

// Slash lists the slash commands and skills the agent has that start with
// prefix, with or without its leading slash, as /name. Commands that only
// work in the agent's own terminal screen are left out.
func Slash(info Info, prefix string) []string {
	prefix = strings.TrimPrefix(prefix, "/")
	var out []string
	for _, name := range slices.Concat(info.SlashCommands, info.Skills) {
		if strings.HasPrefix(name, prefix) && !slices.Contains(info.TerminalCommands, name) {
			out = append(out, "/"+name)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// Files lists the files and folders in fsys that complete prefix, a path from
// the folder fsys is rooted at with an optional leading @, which the
// candidates keep. Folders end in a slash. Hidden entries only come up for a
// prefix that starts with a dot, and names with a space are left out. At most limit are listed.
func Files(fsys fs.FS, prefix string, limit int) []string {
	at := ""
	if strings.HasPrefix(prefix, "@") {
		at, prefix = "@", prefix[1:]
	}
	dir, base := "", prefix
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		dir, base = prefix[:i+1], prefix[i+1:]
	}
	entries, err := fs.ReadDir(fsys, path.Clean(dir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		// A name with a space would read as two words in a mention.
		if !strings.HasPrefix(name, base) || strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".") || strings.ContainsFunc(name, unicode.IsSpace) {
			continue
		}
		if e.IsDir() {
			name += "/"
		}
		out = append(out, at+dir+name)
	}
	sort.Strings(out) // by what is shown: a folder's slash sorts after a dot
	return out[:min(len(out), limit)]
}
