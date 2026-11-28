package reader

import (
	"github.com/charlesrobsampson/osmo/internal/state"
)

// Position is what a Store keeps for a document.
type Position struct {
	Pos int
	WPM int
}

// Store keeps the place in each document under the key the host chose. A
// failed Save is tried again later and never stops the reader.
type Store interface {
	// Load returns the saved position, clamped to words, and false when there
	// is none.
	Load(key string, words int) (Position, bool)
	Save(key string, p Position) error
}

// DirStore keeps positions, and marks, in files in dir, which the host chooses.
func DirStore(dir string) Store { return dirStore{&state.Store{Dir: dir}} }

type dirStore struct{ s *state.Store }

func (d dirStore) Load(key string, words int) (Position, bool) {
	r := d.s.Load(key, words)
	return Position{r.Pos, r.WPM}, r.Pos != 0 || r.WPM != 0
}

func (d dirStore) Save(key string, p Position) error {
	return d.s.Save(key, state.Resume{Pos: p.Pos, WPM: p.WPM})
}
