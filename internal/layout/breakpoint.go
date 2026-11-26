package layout

import (
	"fmt"
	"strings"
)

// Limit is a terminal size in cells. A zero field sets no limit on that axis.
type Limit struct{ Width, Height int }

// Breakpoint names the layout to use instead when the terminal is narrower
// than Under.Width or shorter than Under.Height.
type Breakpoint struct {
	Under Limit
	Use   string
}

// Entry is a named layout and, optionally, what replaces it on a small terminal.
type Entry struct {
	Tree     Tree
	Fallback *Breakpoint
}

// Set holds layouts by name.
type Set map[string]Entry

// Resolve follows fallbacks from the layout called name until one does not
// apply at w by h, and returns that tree and its name. A chain that names
// an unknown layout or comes back to one it has passed is an error.
func Resolve(set Set, name string, w, h int) (Tree, string, error) {
	chain := []string{name}
	for {
		entry, ok := set[name]
		if !ok {
			return Tree{}, "", fmt.Errorf("resolve layout %s: %q is not defined", strings.Join(chain, " -> "), name)
		}
		fb := entry.Fallback
		if fb == nil || !((fb.Under.Width > 0 && w < fb.Under.Width) || (fb.Under.Height > 0 && h < fb.Under.Height)) {
			return entry.Tree, name, nil
		}
		for _, seen := range chain {
			if seen == fb.Use {
				return Tree{}, "", fmt.Errorf("resolve layout %s -> %s: fallback loops", strings.Join(chain, " -> "), fb.Use)
			}
		}
		name = fb.Use
		chain = append(chain, name)
	}
}
