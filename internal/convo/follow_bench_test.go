package convo_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/convo"
)

// BenchmarkFollowerAppendTurn is the cost of one more turn on a long conversation:
// the write and the snapshot the screen gets.
func BenchmarkFollowerAppendTurn(b *testing.B) {
	for _, turns := range []int{1000, 10000} {
		b.Run(fmt.Sprintf("%d turns", turns), func(b *testing.B) {
			f := convo.NewFollower(convo.Auto, nil)
			turn := "=== agent ===\n" + strings.Repeat("some words in a turn. ", 10) + "\n"
			for i := 0; i < turns; i++ {
				_ = f.Write([]byte(turn))
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = f.Write([]byte(turn))
				_ = f.Result()
			}
		})
	}
}
