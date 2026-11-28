package reader

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"
)

// Any valid combination of settings in a file shows up in the options, and the
// options build a reader.
func TestOptionsFromConfigProperty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	rapid.Check(t, func(rt *rapid.T) {
		wpm := rapid.IntRange(1, 2000).Draw(rt, "wpm")
		comma := rapid.IntRange(1, 100).Draw(rt, "comma")
		mode := rapid.SampledFrom([]string{"pivot", "ticker", "scroll", "page"}).Draw(rt, "mode")
		preset := rapid.SampledFrom([]string{"bare", "quiet", "guided", "dash", "cockpit", "pop"}).Draw(rt, "preset")
		block := rapid.SampledFrom([]string{"pause", "skip"}).Draw(rt, "block")
		pivot := rapid.IntRange(0, 255).Draw(rt, "pivot")
		text := fmt.Sprintf(`{"wpm": %d, "comma_mult": %d, "mode": %q, "preset": %q, "blocks": {"code": %q}, "colors": {"pivot": %d}}`,
			wpm, comma, mode, preset, block, pivot)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			rt.Fatal(err)
		}
		o, err := OptionsFromConfig(path)
		if err != nil {
			rt.Fatalf("%s: %v", text, err)
		}
		if o.WPM != wpm || o.Mode != mode || o.Preset != preset || o.Blocks["code"] != block ||
			o.Theme.Pivot != pivot || o.Pacing.CommaMult != float64(comma) {
			rt.Fatalf("%s gave %+v", text, o)
		}
		if _, err := FromString("a b c", o); err != nil {
			rt.Fatalf("options do not build a reader: %v", err)
		}
	})
}
