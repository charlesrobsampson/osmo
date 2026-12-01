package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"
)

func TestSavesThatFailLeaveOnlyTheFinalFiles(t *testing.T) {
	root := t.TempDir()
	runs := 0
	rapid.Check(t, func(r *rapid.T) {
		runs++
		s := &Store{Dir: filepath.Join(root, fmt.Sprint(runs))}
		doc := filepath.Join(root, "doc.md")
		os.WriteFile(doc, []byte("one two three"), 0o600)
		for _, fail := range rapid.SliceOfN(rapid.Bool(), 1, 8).Draw(r, "failures") {
			s.rename = nil
			if fail {
				s.rename = func(string, string) error { return errors.New("killed") }
			}
			s.Save(doc, Resume{Pos: rapid.IntRange(0, 100).Draw(r, "pos"), WPM: 300})
		}
		entries, _ := os.ReadDir(filepath.Join(s.Dir, "resume"))
		for _, e := range entries {
			if filepath.Ext(e.Name()) != ".json" {
				r.Fatalf("leftover %s", e.Name())
			}
		}
	})
}
