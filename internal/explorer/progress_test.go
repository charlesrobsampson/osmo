package explorer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/epubtest"
	"github.com/charlesrobsampson/osmo/internal/state"
)

func hundred() string { return strings.Repeat("word ", 100) }

func TestMeasure(t *testing.T) {
	tests := []struct {
		name         string
		file, text   string
		saved        *state.Resume
		want         Progress
		wantPercent  int
		wantFinished bool
	}{
		{"never opened", "a.txt", hundred(), nil, Progress{Words: 100}, 0, false},
		{"part way", "a.txt", hundred(), &state.Resume{Pos: 40, WPM: 300}, Progress{Pos: 40, Words: 100}, 40, false},
		{"finished", "a.txt", hundred(), &state.Resume{Pos: 100}, Progress{Pos: 100, Words: 100}, 100, true},
		{"file shrank", "a.txt", "just three words", &state.Resume{Pos: 90}, Progress{Pos: 3, Words: 3}, 100, true},
		{"markdown headings are words", "a.md", "# Title\n\nbody text", &state.Resume{Pos: 1}, Progress{Pos: 1, Words: 3}, 33, false},
		{"empty", "a.txt", "", &state.Resume{Pos: 5}, Progress{}, 0, false},
		{"rounds down", "a.txt", "a b c", &state.Resume{Pos: 2}, Progress{Pos: 2, Words: 3}, 66, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := fixture(t, map[string]string{tt.file: tt.text})
			store := &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
			path := filepath.Join(root, tt.file)
			if tt.saved != nil {
				if err := store.Save(path, *tt.saved); err != nil {
					t.Fatal(err)
				}
			}
			got, err := Measure(store, os.DirFS(root), tt.file, path)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if got.Percent() != tt.wantPercent || got.Finished() != tt.wantFinished {
				t.Errorf("percent %d finished %v, want %d %v", got.Percent(), got.Finished(), tt.wantPercent, tt.wantFinished)
			}
		})
	}
}

func TestMeasureWithoutAStore(t *testing.T) {
	root := fixture(t, map[string]string{"a.txt": "one two"})
	for _, store := range []*state.Store{nil, {}} {
		got, err := Measure(store, os.DirFS(root), "a.txt", filepath.Join(root, "a.txt"))
		if err != nil || got != (Progress{Words: 2}) {
			t.Errorf("got %+v, %v", got, err)
		}
	}
}

func TestMeasureMissingFile(t *testing.T) {
	if _, err := Measure(nil, os.DirFS(t.TempDir()), "gone.txt", "gone.txt"); err == nil {
		t.Error("no error for a missing file")
	}
}

func TestPropPercentStaysInRange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		p := Progress{Pos: rapid.IntRange(0, 1000).Draw(t, "pos"), Words: rapid.IntRange(0, 1000).Draw(t, "words")}
		if c := p.Percent(); c < 0 || c > 100 {
			t.Fatalf("%+v is %d%%", p, c)
		}
	})
}

func TestMeasureCountsABookAsTheReaderDoes(t *testing.T) {
	book := string(epubtest.Sample(t))
	for _, file := range []string{"a.epub", "A.EPUB", "renamed"} {
		t.Run(file, func(t *testing.T) {
			root := fixture(t, map[string]string{file: book})
			reader, err := doc.Load(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Measure(nil, os.DirFS(root), file, filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			if got.Words == 0 || got.Words != reader.WordCount() {
				t.Errorf("measured %d words, the reader counts %d", got.Words, reader.WordCount())
			}
		})
	}
}
