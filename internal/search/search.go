// Package search finds plain text in a document. It knows nothing about the
// screen.
package search

import (
	"sort"
	"strings"
	"unicode"

	"github.com/charlesrobsampson/osmo/internal/doc"
)

// Match is a hit: Words words starting at word Pos.
type Match struct {
	Pos, Words int
}

// Index is the text of a document ready to be searched. Words are joined by one
// space, so a query can span words, sentences and paragraphs.
type Index struct {
	exact, folded text
}

// text is the joined words and the byte offset where each word starts.
type text struct {
	s    string
	offs []int
}

func newText(d *doc.Document, fold bool) text {
	var b strings.Builder
	offs := make([]int, len(d.Words))
	for i, w := range d.Words {
		if i > 0 {
			b.WriteByte(' ')
		}
		offs[i] = b.Len()
		if fold {
			b.WriteString(strings.Map(unicode.ToLower, w.Text))
		} else {
			b.WriteString(w.Text)
		}
	}
	return text{b.String(), offs}
}

// New indexes d. Offsets are taken from the folded text itself, because
// lowercasing can change a word's length in bytes.
func New(d *doc.Document) *Index {
	return &Index{exact: newText(d, false), folded: newText(d, true)}
}

// Find returns the leftmost matches, no two sharing a word, of query in order. Runs of
// whitespace in the query count as one space. A query with no uppercase letter
// ignores case; one with any is exact (smart case).
func (x *Index) Find(query string) []Match {
	q := strings.Join(strings.Fields(query), " ")
	if q == "" {
		return nil
	}
	t := x.exact
	if q == strings.Map(unicode.ToLower, q) {
		t = x.folded
	}
	var out []Match
	for from := 0; from < len(t.s); {
		i := strings.Index(t.s[from:], q)
		if i < 0 {
			break
		}
		start, end := from+i, from+i+len(q)
		first, last := t.wordAt(start), t.wordAt(end-1)
		out = append(out, Match{Pos: first, Words: last - first + 1})
		// Resume after the last word touched: two rows for one word would
		// jump to the same place.
		if last+1 == len(t.offs) {
			break
		}
		from = t.offs[last+1]
	}
	return out
}

// wordAt is the word containing byte offset off.
func (t text) wordAt(off int) int {
	return sort.Search(len(t.offs), func(i int) bool { return t.offs[i] > off }) - 1
}
