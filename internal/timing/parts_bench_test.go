package timing

import (
	"strings"
	"testing"
)

// A book-sized text, 200000 words, with a path every tenth word.
func BenchmarkNewEngine(b *testing.B) {
	var text strings.Builder
	for i := 0; i < 20000; i++ {
		text.WriteString("the quick brown fox jumps over the lazy dog and cmd/jybe/queue_test.go\n")
	}
	d := mustParse(b, text.String())
	for _, partLen := range []int{0, 14} {
		b.Run(map[int]string{0: "whole", 14: "parts"}[partLen], func(b *testing.B) {
			cfg := DefaultConfig()
			cfg.PartLen = partLen
			for i := 0; i < b.N; i++ {
				New(d, cfg, NewAutoClock())
			}
		})
	}
}
