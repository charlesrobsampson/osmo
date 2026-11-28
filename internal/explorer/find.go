package explorer

import (
	"bufio"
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

// Result is what Find found, with figures for diagnosing a slow search.
type Result struct {
	Matches   []Match // best first
	Visited   int     // folders read
	Truncated bool    // there were more matches than MaxFindResults
}

// Find looks through the whole tree, not only the folders that are open, for
// files and folders whose name contains the letters of query in order, best
// match first. Files the show state hides are left out.
func Find(fsys fs.FS, query string, show Show) Result {
	query = strings.ToLower(query)
	var r Result
	if query == "" {
		return r
	}
	skipped := skippedFolders(fsys)
	type visit struct {
		dir   string
		depth int
	}
	queue := []visit{{".", 0}}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		des, err := fs.ReadDir(fsys, v.dir)
		if err != nil {
			continue
		}
		r.Visited++
		for _, de := range des {
			name := de.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if de.IsDir() {
				if v.depth < MaxFindDepth && !skipped[name] {
					queue = append(queue, visit{path.Join(v.dir, name), v.depth + 1})
				}
			}
			s, ok := score(strings.ToLower(name), query)
			if !ok {
				continue
			}
			// Only a name that fits is read, so a search over a big tree does
			// not open every file in it.
			e, ok := entryOf(fsys, v.dir, de)
			if !ok || (!e.Dir && !show.Includes(e.Kind)) || (e.Dir && skipped[name]) {
				continue
			}
			r.Matches = append(r.Matches, Match{Entry: e, Score: s})
		}
	}
	slices.SortStableFunc(r.Matches, func(a, b Match) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		if da, db := strings.Count(a.Path, "/"), strings.Count(b.Path, "/"); da != db {
			return da - db
		}
		return strings.Compare(a.Path, b.Path)
	})
	if r.Truncated = len(r.Matches) > MaxFindResults; r.Truncated {
		r.Matches = r.Matches[:MaxFindResults]
	}
	return r
}

// score says how well query (lower case) fits name (lower case), higher being
// better. Letters together beat letters apart, and a start of the name or of a
// word beats the middle of one.
func score(name, query string) (int, bool) {
	best, found := 0, false
	for from := 0; ; {
		i := strings.Index(name[from:], query)
		if i < 0 {
			break
		}
		i += from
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
		from = i + 1
	}
	if found {
		return best, true
	}
	s, at := 500, -1
	for _, q := range []byte(query) {
		next := strings.IndexByte(name[at+1:], q)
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

func isBoundary(b byte) bool { return strings.IndexByte("-_. ", b) >= 0 }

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
