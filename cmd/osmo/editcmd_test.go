package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func fakeEditorScript(t *testing.T, body string) string {
	t.Helper()
	return write(t, "fake-editor", "#!/bin/sh\n"+body+"\n")
}

func TestEditCommand(t *testing.T) {
	notes := func(t *testing.T) string { return write(t, "notes.md", "keep\n") }
	tests := []struct {
		name     string
		script   string
		args     func(t *testing.T) []string
		wantCode int
		wantOut  string
		wantErr  string
		wantFile string // the edited file after the run, when args has one
		wantSeen string // what the editor saw, when set
	}{
		{
			name:     "file is edited in place",
			script:   `printf 'added\n' >> "$1"`,
			args:     func(t *testing.T) []string { return []string{"edit", notes(t)} },
			wantFile: "keep\nadded\n",
		},
		{
			name:     "a file that does not exist yet is created",
			script:   `printf 'fresh\n' > "$1"`,
			args:     func(t *testing.T) []string { return []string{"edit", filepath.Join(t.TempDir(), "new.md")} },
			wantFile: "fresh\n",
		},
		{
			name:    "new draft is printed to stdout",
			script:  `printf 'my text\n' > "$1"`,
			args:    func(*testing.T) []string { return []string{"edit"} },
			wantOut: "my text\n",
		},
		{
			name:   "context is shown and not printed",
			script: `printf 'reply\n' >> "$1"`,
			args: func(t *testing.T) []string {
				return []string{"edit", "--context", write(t, "ctx.txt", "the question\n"), "--comment", "> "}
			},
			wantOut:  "reply\n",
			wantSeen: "> the question\n\n",
		},
		{
			name:     "cancelled exits 1 and prints nothing",
			script:   `printf 'abandoned\n' > "$1"; exit 1`,
			args:     func(*testing.T) []string { return []string{"edit"} },
			wantCode: 1,
		},
		{
			name:     "emptied draft exits 1",
			script:   `: > "$1"`,
			args:     func(*testing.T) []string { return []string{"edit"} },
			wantCode: 1,
		},
		{
			name:     "bad placement",
			script:   `true`,
			args:     func(*testing.T) []string { return []string{"edit", "--placement", "left"} },
			wantCode: 2,
			wantErr:  `unknown placement "left"`,
		},
		{
			name:     "context with a file is refused",
			script:   `true`,
			args:     func(t *testing.T) []string { return []string{"edit", "--context", write(t, "c", "x"), notes(t)} },
			wantCode: 2,
			wantErr:  "context cannot be shown when editing a file in place",
		},
		{
			name:     "two files",
			script:   `true`,
			args:     func(*testing.T) []string { return []string{"edit", "a", "b"} },
			wantCode: 2,
			wantErr:  "at most one file",
		},
		{
			name:     "missing context file",
			script:   `true`,
			args:     func(t *testing.T) []string { return []string{"edit", "--context", filepath.Join(t.TempDir(), "none")} },
			wantCode: 1,
			wantErr:  "read context",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen := filepath.Join(t.TempDir(), "seen")
			editor := fakeEditorScript(t, `head -n 3 "$1" > `+seen+"\n"+tt.script)
			if err := os.Chmod(editor, 0o755); err != nil {
				t.Fatal(err)
			}
			f := newFakeEnv(map[string]string{"EDITOR": editor}, false)
			args := tt.args(t)
			var out, errOut bytes.Buffer
			code := runWith(args, &out, &errOut, f.env)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, errOut.String())
			}
			if out.String() != tt.wantOut {
				t.Errorf("stdout = %q, want %q", out.String(), tt.wantOut)
			}
			if tt.wantErr != "" && !bytes.Contains(errOut.Bytes(), []byte(tt.wantErr)) {
				t.Errorf("stderr = %q, want it to contain %q", errOut.String(), tt.wantErr)
			}
			if tt.wantFile != "" {
				if b, _ := os.ReadFile(args[1]); string(b) != tt.wantFile {
					t.Errorf("file = %q, want %q", b, tt.wantFile)
				}
			}
			if tt.wantSeen != "" {
				if b, _ := os.ReadFile(seen); string(b) != tt.wantSeen {
					t.Errorf("editor saw %q, want %q", b, tt.wantSeen)
				}
			}
		})
	}
}

func TestEditWithoutEditor(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	f := newFakeEnv(nil, false)
	var out, errOut bytes.Buffer
	if code := runWith([]string{"edit"}, &out, &errOut, f.env); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte("no editor found")) {
		t.Errorf("stderr = %q", errOut.String())
	}
}
