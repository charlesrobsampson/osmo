package explorer

import (
	"bufio"
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"
)

const (
	MaxFindDepth   = 8   // folders below the root that Find goes into
	MaxFindResults = 200 // matches Find returns
)

// skippedDirs are never searched, besides the dot folders and the folders the
// root .gitignore names.
var skippedDirs = []string{"node_modules", "vendor", "__pycache__", "target", "dist", "build"}

// Match is a file or folder whose name fits the query.
type Match struct {
	Entry
	Score int
}

// Result is what Find found.
type Result struct {
	Matches   []Match // best first
	Truncated bool    // there were more matches than MaxFindResults
}

// Find looks through the whole tree, not only the folders that are open, for
// files and folders whose name contains the letters of query in order, best
// match first. Files the show state hides are left out. It stops and finds
// nothing once ctx is done, so a search that a newer query has replaced does
// not keep walking.
func Find(ctx context.Context, fsys fs.FS, query string, show Show) Result {
	needle := []rune(strings.ToLower(query))
	if len(needle) == 0 {
		return Result{}
	}
	type candidate struct {
		dir   string
		entry fs.DirEntry
		score int
		path  string
	}
	var candidates []candidate
	skipped := skippedFolders(fsys)
	type visit struct {
		dir   string
		depth int
	}
	queue := []visit{{".", 0}}
	for len(queue) > 0 {
		if ctx.Err() != nil {
			return Result{}
		}
		v := queue[0]
		queue = queue[1:]
		des, err := fs.ReadDir(fsys, v.dir)
		if err != nil {
			continue
		}
		for _, de := range des {
			name := de.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if de.IsDir() {
				if skipped[name] {
					continue
				}
				if v.depth < MaxFindDepth {
					queue = append(queue, visit{path.Join(v.dir, name), v.depth + 1})
				}
			}
			if s, ok := score([]rune(strings.ToLower(name)), needle); ok {
				candidates = append(candidates, candidate{v.dir, de, s, path.Join(v.dir, name)})
			}
		}
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		if a.score != b.score {
			return b.score - a.score
		}
		if da, db := strings.Count(a.path, "/"), strings.Count(b.path, "/"); da != db {
			return da - db
		}
		return strings.Compare(a.path, b.path)
	})
	// Only the names that fit are read, best first and no more than are
	// returned, so a short query over a big tree does not open every file.
	var r Result
	for _, c := range candidates {
		if ctx.Err() != nil {
			return Result{}
		}
		e, ok := entryOf(fsys, c.dir, c.entry)
		if !ok || (!e.Dir && !show.Includes(e.Kind)) {
			continue
		}
		if len(r.Matches) == MaxFindResults {
			r.Truncated = true
			break
		}
		r.Matches = append(r.Matches, Match{Entry: e, Score: c.score})
	}
	return r
}

// score says how well query fits name (both lower case), higher being better.
// Letters together beat letters apart, and a start of the name or of a word
// beats the middle of one. Both are runes, so a letter that takes more than
// one byte is one letter.
func score(name, query []rune) (int, bool) {
	best, found := 0, false
	for i := 0; i+len(query) <= len(name); i++ {
		if !slices.Equal(name[i:i+len(query)], query) {
			continue
		}
		s := 1000 - i - (len(name) - len(query))
		switch {
		case i == 0:
			s += 200
		case isBoundary(name[i-1]):
			s += 100
		}
		if !found || s > best {
			best, found = s, true
		}
	}
	if found {
		return best, true
	}
	s, at := 500, -1
	for _, q := range query {
		next := slices.Index(name[at+1:], q)
		if next < 0 {
			return 0, false
		}
		next += at + 1
		if next == at+1 && at >= 0 {
			s += 15
		} else {
			s -= next - at - 1
		}
		if next == 0 || isBoundary(name[next-1]) {
			s += 10
		}
		at = next
	}
	return s, true
}

func isBoundary(r rune) bool { return strings.ContainsRune("-_. ", r) }

// skippedFolders is the names of the folders Find leaves alone. Of the root
// .gitignore only plain names are used (a line like build or /build/): a line
// with a glob, a path, or a negation is not guessed at, so the folder stays.
func skippedFolders(fsys fs.FS) map[string]bool {
	skipped := map[string]bool{}
	for _, n := range skippedDirs {
		skipped[n] = true
	}
	f, err := fsys.Open(".gitignore")
	if err != nil {
		return skipped
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "/"), "/")
		if line != "" && !strings.ContainsAny(line, "/*?[!#\\") {
			skipped[line] = true
		}
	}
	return skipped
}
