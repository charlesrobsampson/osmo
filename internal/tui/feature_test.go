package tui

import (
	"testing"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

func TestEveryBindingHasAHandler(t *testing.T) {
	for _, f := range keys.Registered() {
		for _, b := range f.Bindings {
			if _, ok := action(b.Action); !ok {
				t.Errorf("feature %q binds %q to %q, which nothing handles", f.Name, b.Seq, b.Action)
			}
		}
	}
}

func TestFeaturesAreRegisteredOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range features {
		if seen[f.name] {
			t.Errorf("feature %q registered twice", f.name)
		}
		seen[f.name] = true
	}
}
