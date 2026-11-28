package cells

import "testing"

func BenchmarkParts(b *testing.B) {
	for _, tt := range []struct{ name, token string }{
		{"ordinary word", "reading"},
		{"path", "cmd/jybe/queue_test.go"},
		{"unbroken", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	} {
		b.Run(tt.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Parts(tt.token, 14)
			}
		})
	}
}
