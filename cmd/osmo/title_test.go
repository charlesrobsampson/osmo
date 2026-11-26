package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTitleRowNamesWhatIsRead(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T) *fakeEnv
		want string
	}{
		{"file", func(t *testing.T) *fakeEnv {
			f := newFakeEnv(nil, true)
			runWith([]string{write(t, "essay.md", "some words here\n")}, &bytes.Buffer{}, &bytes.Buffer{}, f.env)
			return f
		}, "essay.md"},
		{"piped text", func(t *testing.T) *fakeEnv {
			f := stdinEnv("some words here\n")
			runWith(nil, &bytes.Buffer{}, &bytes.Buffer{}, f.env)
			return f
		}, "stdin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.run(t)
			if f.runs != 1 {
				t.Fatalf("started %d times, want 1", f.runs)
			}
			if first, _, _ := strings.Cut(viewOf(t, f.started), "\n"); strings.TrimSpace(first) != tt.want {
				t.Errorf("first row %q, want %q", first, tt.want)
			}
		})
	}
}
