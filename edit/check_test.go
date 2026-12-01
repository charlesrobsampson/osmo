package edit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/edit"
)

// pathWith puts executables of the given names on an otherwise empty PATH.
func pathWith(t *testing.T, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestPrepareRefusesAnEditorThatCannotWork(t *testing.T) {
	pathWith(t, "vi", "nano", "code", "subl", "codium")
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	tests := []struct {
		name    string
		req     edit.Request
		want    error // nil: the editor can run
		message string
	}{
		{"nothing set falls back to vi", edit.Request{Getenv: env()}, nil, ""},
		{"nothing set and no fallback", edit.Request{Getenv: env(), NoFallback: true}, edit.ErrNoEditor, "set $VISUAL or $EDITOR"},
		{"VISUAL is enough", edit.Request{Getenv: env("VISUAL", "nano"), NoFallback: true}, nil, ""},
		{"EDITOR is enough", edit.Request{Getenv: env("EDITOR", "nano"), NoFallback: true}, nil, ""},
		{"not on PATH", edit.Request{Getenv: env("VISUAL", "osmo-no-such-editor")}, edit.ErrNoEditor, `"osmo-no-such-editor" is not on PATH`},
		{"gui editor that returns at once", edit.Request{Getenv: env("VISUAL", "code")}, edit.ErrEditorDetaches, `code --wait`},
		{"gui editor with --wait", edit.Request{Getenv: env("VISUAL", "code --wait")}, nil, ""},
		{"gui editor with -w", edit.Request{Getenv: env("VISUAL", "subl -w")}, nil, ""},
		{"gui editor by path", edit.Request{Getenv: env("VISUAL", filepath.Join(os.Getenv("PATH"), "codium"))}, edit.ErrEditorDetaches, "codium"},
		{"a terminal editor that is not on the list", edit.Request{Getenv: env("VISUAL", "nano")}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.Text = "x\n"
			p, err := edit.Prepare(tt.req)
			if p != nil {
				defer p.Close()
			}
			if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if tt.message != "" && !strings.Contains(err.Error(), tt.message) {
				t.Errorf("err = %q, want it to say %q", err, tt.message)
			}
		})
	}
}

func TestPrepareChecksBeforeWritingTheDraft(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("PATH", t.TempDir())
	if _, err := edit.Prepare(edit.Request{Text: "x\n", Getenv: func(string) string { return "" }, NoFallback: true}); !errors.Is(err, edit.ErrNoEditor) {
		t.Fatalf("err = %v", err)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("a refused editor left %d files behind", len(left))
	}
}

func TestExitCodeOfTheEditor(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   int
	}{
		{"clean", `true`, 0},
		{"exit 3", `exit 3`, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := edit.Prepare(edit.Request{Text: "x\n", Editor: fakeEditor(t, tt.script), Getenv: noEnv})
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			if _, err := p.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := p.ExitCode(); got != tt.want {
				t.Errorf("ExitCode = %d, want %d", got, tt.want)
			}
		})
	}
}
