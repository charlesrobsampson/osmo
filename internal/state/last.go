package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// lastData is the JSON of the last-document file.
type lastData struct {
	V    int    `json:"v"`
	Path string `json:"path"`
}

func (s *Store) lastFile() string { return filepath.Join(s.Dir, "last.json") }

// SaveLast records path, made absolute, as the last document read, for osmo -c.
func (s *Store) SaveLast(path string) error {
	if s == nil || s.Dir == "" {
		return errors.New("state: no state directory")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	b, err := json.Marshal(lastData{V: version, Path: abs})
	if err != nil {
		return err
	}
	return s.writeAtomic(s.lastFile(), append(b, '\n'))
}

// Last returns the last document recorded. It never fails: a missing, corrupt
// or foreign file, or a path that is not absolute, means none.
func (s *Store) Last() (string, bool) {
	if s == nil || s.Dir == "" {
		return "", false
	}
	b, err := os.ReadFile(s.lastFile())
	if err != nil {
		return "", false
	}
	var d lastData
	if json.Unmarshal(b, &d) != nil || d.V != version || !filepath.IsAbs(d.Path) {
		return "", false
	}
	return d.Path, true
}
