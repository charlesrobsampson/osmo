package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// MaxTrail is how many large jumps the trail remembers.
const MaxTrail = 100

// IsLocalMark says whether r names a mark kept with its document: a lowercase
// letter or a digit.
func IsLocalMark(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
}

// IsGlobalMark says whether r names a mark shared by all documents: a capital.
func IsGlobalMark(r rune) bool { return r >= 'A' && r <= 'Z' }

// Trail is the jump list: the positions the reader left by large jumps, oldest
// first. Cur is where the reader stands in it; len(Entries) means at the
// present, past the newest entry, and a smaller value means stepped back.
type Trail struct {
	Entries []int
	Cur     int
}

// Push records from as a position just left. A jump made after stepping back
// discards the forward entries, as a browser does. A repeat of the newest
// entry is not added.
func (t *Trail) Push(from int) {
	if t.Cur < len(t.Entries) {
		t.Entries = t.Entries[:t.Cur+1]
	}
	if n := len(t.Entries); n == 0 || t.Entries[n-1] != from {
		t.Entries = append(t.Entries, from)
	}
	t.trim()
	t.Cur = len(t.Entries)
}

// trim drops the oldest entries beyond MaxTrail, keeping Cur on the same one.
func (t *Trail) trim() {
	if over := len(t.Entries) - MaxTrail; over > 0 {
		t.Entries = append(t.Entries[:0], t.Entries[over:]...)
		t.Cur = max(t.Cur-over, 0)
	}
}

// Back steps to the previous entry. at is where the reader is now: leaving
// the present records it, so Forward can return.
func (t *Trail) Back(at int) (pos int, ok bool) {
	if t.Cur >= len(t.Entries) {
		if len(t.Entries) == 0 {
			return 0, false
		}
		if t.Entries[len(t.Entries)-1] != at {
			t.Entries = append(t.Entries, at)
		}
		t.trim()
		t.Cur = len(t.Entries) - 1
	}
	if t.Cur == 0 {
		return 0, false
	}
	t.Cur--
	return t.Entries[t.Cur], true
}

// Forward steps to the next entry after a Back.
func (t *Trail) Forward() (pos int, ok bool) {
	if t.Cur+1 >= len(t.Entries) {
		return 0, false
	}
	t.Cur++
	return t.Entries[t.Cur], true
}

// clamp drops positions outside a document of the given number of words. The
// count itself stays: it is the end, where a reader that finished stands.
func (t *Trail) clamp(words int) {
	kept := t.Entries[:0:0]
	cur := t.Cur
	for i, p := range t.Entries {
		if p >= 0 && p <= words {
			kept = append(kept, p)
		} else if i < t.Cur {
			cur--
		}
	}
	t.Entries, t.Cur = kept, min(max(cur, 0), len(kept))
	t.trim()
}

// Marks is what a document keeps beside its resume position.
type Marks struct {
	Local map[rune]int
	Trail Trail

	// Folds are the positions of the headings whose sections the tree shows
	// collapsed. Like marks they are word positions, so editing the document
	// above a fold can move it.
	Folds []int
}

// Set names pos with r. It reports false for a letter that is not a local mark.
func (m *Marks) Set(r rune, pos int) bool {
	if !IsLocalMark(r) {
		return false
	}
	if m.Local == nil {
		m.Local = map[rune]int{}
	}
	m.Local[r] = pos
	return true
}

// marksData is the marks part of a document's file. The raw messages let a
// damaged part be dropped without losing the resume position beside it.
type marksData struct {
	Marks    json.RawMessage `json:"marks,omitempty"`
	Trail    json.RawMessage `json:"trail,omitempty"`
	TrailCur int             `json:"trail_cur,omitempty"`
	Folds    json.RawMessage `json:"folds,omitempty"`
}

func encodeMarks(m Marks) (marksData, error) {
	var d marksData
	local := make(map[string]int, len(m.Local))
	for r, p := range m.Local {
		local[string(r)] = p
	}
	var err error
	if len(local) > 0 {
		if d.Marks, err = json.Marshal(local); err != nil {
			return d, err
		}
	}
	if len(m.Trail.Entries) > 0 {
		if d.Trail, err = json.Marshal(m.Trail.Entries); err != nil {
			return d, err
		}
	}
	d.TrailCur = m.Trail.Cur
	if len(m.Folds) > 0 {
		if d.Folds, err = json.Marshal(m.Folds); err != nil {
			return d, err
		}
	}
	return d, nil
}

func decodeMarks(d marksData, words int) Marks {
	var m Marks
	var local map[string]int
	if json.Unmarshal(d.Marks, &local) == nil {
		for k, p := range local {
			if r := []rune(k); len(r) == 1 && IsLocalMark(r[0]) && p >= 0 && p < words {
				m.Set(r[0], p)
			}
		}
	}
	if json.Unmarshal(d.Trail, &m.Trail.Entries) == nil {
		m.Trail.Cur = d.TrailCur
		m.Trail.clamp(words)
	} else {
		m.Trail = Trail{}
	}
	var folds []int
	if json.Unmarshal(d.Folds, &folds) == nil {
		slices.Sort(folds)
		m.Folds = slices.DeleteFunc(slices.Compact(folds), func(p int) bool { return p < 0 || p >= words })
	}
	return m
}

// LoadMarks returns the marks and jump list saved for the document at path,
// clamped to a document of the given number of words. It never fails: a
// missing or damaged file gives none.
func (s *Store) LoadMarks(path string, words int) Marks {
	if s == nil || s.Dir == "" {
		return Marks{}
	}
	d, ok := s.read(path)
	if !ok {
		return Marks{}
	}
	return decodeMarks(d.marksData, words)
}

// SaveMarks stores m for the document at path, keeping its resume position.
func (s *Store) SaveMarks(path string, m Marks) error {
	if s == nil || s.Dir == "" {
		return errors.New("state: no state directory")
	}
	md, err := encodeMarks(m)
	if err != nil {
		return err
	}
	d, _ := s.read(path)
	d.V, d.marksData = version, md
	return s.write(path, d)
}

// Global is a capital mark: a position in a named document.
type Global struct {
	Path string `json:"path"`
	Pos  int    `json:"pos"`
}

type globalsData struct {
	V     int               `json:"v"`
	Marks map[string]Global `json:"marks"`
}

func (s *Store) globalsFile() string { return filepath.Join(s.Dir, "globals.json") }

// Globals returns the capital marks. It never fails: a missing or damaged
// file, and entries that are not a capital with an absolute path, mean none.
func (s *Store) Globals() map[rune]Global {
	out := map[rune]Global{}
	if s == nil || s.Dir == "" {
		return out
	}
	b, err := os.ReadFile(s.globalsFile())
	if err != nil {
		return out
	}
	var d globalsData
	if json.Unmarshal(b, &d) != nil || d.V != version {
		return out
	}
	for k, g := range d.Marks {
		if r := []rune(k); len(r) == 1 && IsGlobalMark(r[0]) && filepath.IsAbs(g.Path) && g.Pos >= 0 {
			out[r[0]] = g
		}
	}
	return out
}

// SetGlobal makes the capital mark r point at pos in the document at path.
func (s *Store) SetGlobal(r rune, path string, pos int) error {
	if s == nil || s.Dir == "" {
		return errors.New("state: no state directory")
	}
	if !IsGlobalMark(r) {
		return errors.New("state: not a capital mark")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	d := globalsData{V: version, Marks: map[string]Global{}}
	for k, g := range s.Globals() {
		d.Marks[string(k)] = g
	}
	d.Marks[string(r)] = Global{Path: abs, Pos: pos}
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return s.writeAtomic(s.globalsFile(), append(b, '\n'))
}
