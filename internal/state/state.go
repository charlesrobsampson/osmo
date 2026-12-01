package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/charlesrobsampson/osmo/internal/atomicfile"
)

const (
	version = 1

	// The valid speeds. These match timing.MinWPM and timing.MaxWPM, which a
	// test pins; the package keeps its own copy so it does not depend on timing.
	minWPM = 1
	maxWPM = 2000
)

// Resume is where a document was left: a word position from 0 to the word count
// (the count itself means finished, as in timing.Engine.Pos) and the speed.
// A WPM of 0 means none was saved: use the default.
type Resume struct {
	Pos int
	WPM int
}

// fileData is the JSON on disk. Unknown keys are ignored, so later features can
// add to the same version.
type fileData struct {
	V   int `json:"v"`
	Pos int `json:"pos"`
	WPM int `json:"wpm"`
	marksData
}

// Store keeps one small file per document under Dir. The zero Store has no
// directory: it saves nothing and loads the start.
type Store struct {
	Dir string

	rename func(oldpath, newpath string) error // nil is os.Rename; tests fail it
}

// DefaultStore keeps state under $XDG_STATE_HOME/osmo, or ~/.local/state/osmo.
func DefaultStore() *Store {
	return DefaultStoreFrom(os.Getenv, os.UserHomeDir)
}

// DefaultStoreFrom is DefaultStore with the environment and home given. Its
// Dir is empty when no home can be found.
func DefaultStoreFrom(getenv func(string) string, home func() (string, error)) *Store {
	return &Store{Dir: stateDir(getenv, home)}
}

// stateDir picks the state directory; empty when no home can be found. A
// relative XDG_STATE_HOME is ignored, as the XDG rules say. A nil home finds none.
func stateDir(getenv func(string) string, home func() (string, error)) string {
	if x := getenv("XDG_STATE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "osmo")
	}
	if home == nil {
		return ""
	}
	h, err := home()
	if err != nil || h == "" {
		return ""
	}
	return filepath.Join(h, ".local", "state", "osmo")
}

// Load returns the saved position and speed for the document at path. It never
// fails: a missing, unreadable or corrupt file gives the start (the zero
// Resume). The position is clamped to 0..words, so a document that shrank
// cannot put the reader past its end.
func Load(path string, words int) Resume { return DefaultStore().Load(path, words) }

// Save stores r for the document at path, atomically.
func Save(path string, r Resume) error { return DefaultStore().Save(path, r) }

// Load is the package function Load on this store.
func (s *Store) Load(path string, words int) Resume {
	if s == nil || s.Dir == "" {
		return Resume{}
	}
	d, ok := s.read(path)
	if !ok {
		return Resume{}
	}
	r := Resume{Pos: min(max(d.Pos, 0), max(words, 0)), WPM: d.WPM}
	if r.WPM < minWPM || r.WPM > maxWPM {
		r.WPM = 0
	}
	return r
}

// Save is the package function Save on this store. It writes a temporary file
// beside the target and renames it over, so a crash leaves either the old file
// or the new one, never half of one. On failure the old file is untouched.
func (s *Store) Save(path string, r Resume) error {
	if s == nil || s.Dir == "" {
		return errors.New("state: no state directory")
	}
	d, _ := s.read(path) // keep the marks beside the position
	d.V, d.Pos, d.WPM = version, r.Pos, r.WPM
	return s.write(path, d)
}

// read returns the document's file; ok is false when it is missing, damaged or
// from another version.
func (s *Store) read(path string) (fileData, bool) {
	var d fileData
	b, err := os.ReadFile(s.file(path))
	if err != nil || json.Unmarshal(b, &d) != nil || d.V != version {
		return fileData{}, false
	}
	return d, true
}

func (s *Store) write(path string, d fileData) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return s.writeAtomic(s.file(path), append(b, '\n'))
}

// writeAtomic writes data to target, creating the directory if needed.
func (s *Store) writeAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := atomicfile.Write(target, data, 0o600, atomicfile.Hooks{Rename: s.rename}); err != nil {
		return err
	}
	if d, derr := os.Open(dir); derr == nil { // best effort: make the rename durable
		d.Sync()
		d.Close()
	}
	return nil
}

// staleTempAge is how old a leftover temporary file must be before it is
// certainly not a write in progress.
const staleTempAge = 24 * time.Hour

// SweepTemps removes the temporary files that earlier crashed writes left in
// the state directory, its resume folder and its image caches, and returns
// how many it removed. Only files atomicfile named, older than a day.
func (s *Store) SweepTemps(now time.Time) (removed int, err error) {
	if s == nil || s.Dir == "" {
		return 0, nil
	}
	dirs := []string{s.Dir, filepath.Join(s.Dir, "resume")}
	books, _ := filepath.Glob(filepath.Join(s.Dir, "cache", "epub", "*"))
	for _, dir := range append(dirs, books...) {
		n, derr := atomicfile.SweepStale(dir, now, staleTempAge)
		removed += n
		err = errors.Join(err, derr)
	}
	return removed, err
}

// file is where the state of the document at path lives.
func (s *Store) file(path string) string {
	return filepath.Join(s.Dir, "resume", docID(path)+".json")
}

// docID is a stable id of a file: a hash of its absolute path with symlinks
// resolved. Editing the file keeps the id; moving or renaming it changes it.
func docID(path string) string {
	p := path
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if res, err := filepath.EvalSymlinks(p); err == nil {
		p = res
	}
	sum := sha256.Sum256([]byte(filepath.Clean(p)))
	return hex.EncodeToString(sum[:16])
}
