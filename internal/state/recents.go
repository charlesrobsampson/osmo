package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// MaxRecents is how many documents the recents list keeps.
const MaxRecents = 20

type recentsData struct {
	V     int      `json:"v"`
	Paths []string `json:"paths"`
}

func (s *Store) recentsFile() string { return filepath.Join(s.Dir, "recents.json") }

// AddRecent puts path, made absolute, at the front of the recents list. A file
// already in the list moves up instead of being listed twice.
func (s *Store) AddRecent(path string) error {
	if s == nil || s.Dir == "" {
		return errors.New("state: no state directory")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("add recent %s: %w", path, err)
	}
	paths := append([]string{abs}, slices.DeleteFunc(s.Recents(), func(p string) bool { return p == abs })...)
	b, err := json.Marshal(recentsData{V: version, Paths: paths[:min(len(paths), MaxRecents)]})
	if err != nil {
		return fmt.Errorf("add recent %s: %w", path, err)
	}
	return s.writeAtomic(s.recentsFile(), append(b, '\n'))
}

// Recents lists the documents opened last, newest first, leaving out the ones
// that are gone. It never fails: a missing, corrupt or foreign file means none.
func (s *Store) Recents() []string {
	return slices.DeleteFunc(s.readRecents(), func(p string) bool {
		info, err := os.Stat(p)
		return err != nil || !info.Mode().IsRegular()
	})
}

func (s *Store) readRecents() []string {
	if s == nil || s.Dir == "" {
		return nil
	}
	b, err := os.ReadFile(s.recentsFile())
	if err != nil {
		return nil
	}
	var d recentsData
	if json.Unmarshal(b, &d) != nil || d.V != version {
		return nil
	}
	return slices.DeleteFunc(d.Paths, func(p string) bool { return !filepath.IsAbs(p) })
}
