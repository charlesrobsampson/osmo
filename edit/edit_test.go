package edit_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/edit"
)

// fakeEditor writes a shell script that is run as the editor with the draft
// path as $1.
func fakeEditor(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-editor")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func noEnv(string) string { return "" }

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		request  edit.Request
		script   string
		want     edit.Result
		wantFile string // what the draft file held when the editor started
	}{
		{
			name:    "edits the draft",
			request: edit.Request{Text: "hello\n"},
			script:  `printf 'hello world\n' > "$1"`,
			want:    edit.Result{Text: "hello world\n", Changed: true},
		},
		{
			name:    "leaves it unchanged",
			request: edit.Request{Text: "hello\n"},
			script:  `true`,
			want:    edit.Result{Text: "hello\n"},
		},
		{
			name:    "a missing final newline is not a change",
			request: edit.Request{Text: "hello"},
			script:  `printf 'hello\n' > "$1"`,
			want:    edit.Result{Text: "hello\n"},
		},
		{
			name:    "empty draft is cancelled",
			request: edit.Request{Text: "hello\n"},
			script:  `: > "$1"`,
			want:    edit.Result{Text: "", Changed: true, Cancelled: true},
		},
		{
			name:    "whitespace only is cancelled",
			request: edit.Request{Text: "hello\n"},
			script:  `printf ' \n\n' > "$1"`,
			want:    edit.Result{Text: " \n\n", Changed: true, Cancelled: true},
		},
		{
			name:    "non-zero exit is cancelled",
			request: edit.Request{Text: "hello\n"},
			script:  `printf 'changed\n' > "$1"; exit 3`,
			want:    edit.Result{Text: "changed\n", Changed: true, Cancelled: true},
		},
		{
			name:     "context is shown above the draft and stripped",
			request:  edit.Request{Text: "my reply\n", Context: "question one\nquestion two"},
			script:   `printf 'my reply, edited\n' >> "$1"`,
			want:     edit.Result{Text: "my reply\nmy reply, edited\n", Changed: true},
			wantFile: "# question one\n# question two\n\nmy reply\n",
		},
		{
			name:     "a draft line that starts with the prefix survives",
			request:  edit.Request{Text: "# not context\nbody\n", Context: "why"},
			script:   `true`,
			want:     edit.Result{Text: "# not context\nbody\n"},
			wantFile: "# why\n\n# not context\nbody\n",
		},
		{
			name:     "context lines the person deleted are not an error",
			request:  edit.Request{Text: "body\n", Context: "a\nb"},
			script:   `sed 1d "$1" > "$1.tmp"; cat "$1.tmp" > "$1"; rm "$1.tmp"`,
			want:     edit.Result{Text: "# b\n\nbody\n", Changed: true},
			wantFile: "# a\n# b\n\nbody\n",
		},
		{
			name:     "explicit comment prefix",
			request:  edit.Request{Text: "x\n", Context: "ctx", Comment: "> "},
			script:   `true`,
			want:     edit.Result{Text: "x\n"},
			wantFile: "> ctx\n\nx\n",
		},
		{
			name:     "comment prefix from the go extension",
			request:  edit.Request{Text: "x\n", Context: "ctx", Ext: ".go"},
			script:   `true`,
			want:     edit.Result{Text: "x\n"},
			wantFile: "// ctx\n\nx\n",
		},
		{
			name:     "comment prefix from the sql extension",
			request:  edit.Request{Text: "x\n", Context: "ctx", Ext: ".sql"},
			script:   `true`,
			want:     edit.Result{Text: "x\n"},
			wantFile: "-- ctx\n\nx\n",
		},
		{
			name:     "the draft is a markdown file by default",
			request:  edit.Request{Text: "x\n"},
			script:   `case "$1" in *.md) ;; *) exit 9 ;; esac`,
			want:     edit.Result{Text: "x\n"},
			wantFile: "x\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen := filepath.Join(t.TempDir(), "seen")
			tt.request.Editor = fakeEditor(t, `cp "$1" `+seen+"\n"+tt.script)
			tt.request.Getenv = noEnv
			got, err := edit.Run(context.Background(), tt.request)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
			b, _ := os.ReadFile(seen)
			if tt.wantFile != "" && string(b) != tt.wantFile {
				t.Errorf("editor saw %q, want %q", b, tt.wantFile)
			}
		})
	}
}

func TestRunInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.go")
	original := "# real content\n// more\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := edit.Run(context.Background(), edit.Request{
		Path:   path,
		Editor: fakeEditor(t, `printf 'added\n' >> "$1"`),
		Getenv: noEnv,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := (edit.Result{Text: original + "added\n", Changed: true}); got != want {
		t.Errorf("result = %+v, want %+v", got, want)
	}
	if b, _ := os.ReadFile(path); string(b) != original+"added\n" {
		t.Errorf("file = %q", b)
	}
}

func TestRunInPlaceUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(path, []byte("# keep\n"), 0o600)
	got, err := edit.Run(context.Background(), edit.Request{Path: path, Editor: fakeEditor(t, `true`), Getenv: noEnv})
	if err != nil {
		t.Fatal(err)
	}
	if got.Changed || got.Cancelled || got.Text != "# keep\n" {
		t.Errorf("result = %+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the file was removed: %v", err)
	}
}

func TestRunErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	os.WriteFile(path, nil, 0o600)
	tests := []struct {
		name    string
		request edit.Request
		want    error
	}{
		{"context with a path", edit.Request{Path: path, Context: "c", Editor: "true"}, edit.ErrContextWithPath},
		{"text with a path", edit.Request{Path: path, Text: "t", Editor: "true"}, edit.ErrContextWithPath},
		{"editor not on the path", edit.Request{Editor: "osmo-no-such-editor-xyz"}, edit.ErrNoEditor},
		{"no environment and a missing vi", edit.Request{Getenv: noEnv, Editor: " "}, nil},
	}
	t.Setenv("PATH", t.TempDir())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := edit.Run(context.Background(), tt.request)
			if tt.want == nil {
				// whitespace-only Editor counts as unset, so vi is looked up and is not on PATH
				if !errors.Is(err, edit.ErrNoEditor) {
					t.Errorf("err = %v, want ErrNoEditor", err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestEditorFromEnvironment(t *testing.T) {
	visual := fakeEditor(t, `printf 'visual\n' > "$1"`)
	plain := fakeEditor(t, `for f; do :; done; printf 'editor\n' > "$f"`)
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"visual first", map[string]string{"VISUAL": visual, "EDITOR": plain}, "visual\n"},
		{"editor second", map[string]string{"EDITOR": plain}, "editor\n"},
		{"editor with arguments", map[string]string{"EDITOR": plain + " --wait"}, "editor\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := edit.Run(context.Background(), edit.Request{Text: "x", Getenv: func(k string) string { return tt.env[k] }})
			if err != nil {
				t.Fatal(err)
			}
			if got.Text != tt.want {
				t.Errorf("text = %q, want %q", got.Text, tt.want)
			}
		})
	}
}

func TestRunRemovesTheDraft(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	for _, script := range []string{`true`, `exit 1`} {
		if _, err := edit.Run(context.Background(), edit.Request{Text: "x", Editor: fakeEditor(t, script), Getenv: noEnv}); err != nil {
			t.Fatal(err)
		}
		if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
			t.Errorf("after %q the temp directory holds %d entries", script, len(entries))
		}
	}
}

func TestRunSeesSaves(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	var saves []string
	onSave := func(r edit.Result) {
		mu.Lock()
		saves = append(saves, r.Text)
		n := len(saves)
		mu.Unlock()
		os.WriteFile(filepath.Join(dir, "ack"+string(rune('0'+n))), nil, 0o600)
	}
	// The editor waits for the host to acknowledge each save before it goes on.
	script := `
wait_for() { while [ ! -e "` + dir + `/$1" ]; do sleep 0.01; done; }
printf 'one\n' > "$1"; wait_for ack1
printf 'two, longer\n' > "$1"; wait_for ack2`
	got, err := edit.Run(context.Background(), edit.Request{
		Text: "x", Editor: fakeEditor(t, script), Getenv: noEnv, Poll: 5 * time.Millisecond, OnSave: onSave,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "two, longer\n" {
		t.Errorf("text = %q", got.Text)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(saves, "|") != "one\n|two, longer\n" {
		t.Errorf("saves = %q", saves)
	}
}

func TestRunSaveIsNotReportedHalfWritten(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	var saves []string
	onSave := func(r edit.Result) {
		mu.Lock()
		saves = append(saves, r.Text)
		mu.Unlock()
		os.WriteFile(filepath.Join(dir, "ack"), nil, 0o600)
	}
	// The editor truncates the draft and writes it much later than a poll
	// interval, as an editor that saves in two steps would.
	script := `
: > "$1"; sleep 0.2; printf 'the whole text\n' > "$1"
while [ ! -e "` + dir + `/ack" ]; do sleep 0.01; done`
	_, err := edit.Run(context.Background(), edit.Request{
		Text: "x", Editor: fakeEditor(t, script), Getenv: noEnv, Poll: 5 * time.Millisecond, OnSave: onSave,
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(saves, "|") != "the whole text\n" {
		t.Errorf("saves = %q", saves)
	}
}

func TestRunCancelledByContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := filepath.Join(t.TempDir(), "started")
	go func() {
		for {
			if _, err := os.Stat(started); err == nil {
				cancel()
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	_, err := edit.Run(ctx, edit.Request{Text: "x", Editor: fakeEditor(t, `touch `+started+`; exec sleep 30`), Getenv: noEnv})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestTmuxUnreachableFallsBackToHandover(t *testing.T) {
	// A dead socket, with a tmux that answers -V but not the server.
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\n[ \"$1\" = -V ] && { echo 'tmux 3.4'; exit 0; }\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	env := map[string]string{"TMUX": filepath.Join(t.TempDir(), "dead") + ",1,0"}
	got, err := edit.Run(context.Background(), edit.Request{
		Text: "x", Editor: fakeEditor(t, `printf 'via handover\n' > "$1"`), Getenv: func(k string) string { return env[k] },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "via handover\n" {
		t.Errorf("text = %q", got.Text)
	}
}

func TestTmuxOlderThanThreeFallsBackToHandover(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\n[ \"$1\" = -V ] && { echo 'tmux 2.9a'; exit 0; }\nexit 0\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	env := map[string]string{"TMUX": "/some/socket,1,0"}
	p, err := edit.Prepare(edit.Request{Text: "x", Editor: "true", Getenv: func(k string) string { return env[k] }})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Split() {
		t.Error("tmux 2.9a was used for a split")
	}
}

func TestPlacementReplaceNeverSplits(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	env := map[string]string{"TMUX": "/some/socket,1,0"}
	for placement, wantSplit := range map[edit.Placement]bool{edit.Beside: true, edit.Replace: false} {
		p, err := edit.Prepare(edit.Request{Text: "x", Editor: "true", Placement: placement, Getenv: func(k string) string { return env[k] }})
		if err != nil {
			t.Fatal(err)
		}
		if p.Split() != wantSplit {
			t.Errorf("%s: Split() = %v, want %v", placement, p.Split(), wantSplit)
		}
		p.Close()
	}
}

func TestParsePlacement(t *testing.T) {
	for in, want := range map[string]edit.Placement{"": edit.Beside, "below": edit.Below, "window": edit.Window, "replace": edit.Replace, "beside": edit.Beside} {
		got, err := edit.ParsePlacement(in)
		if err != nil || got != want {
			t.Errorf("ParsePlacement(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := edit.ParsePlacement("left"); err == nil {
		t.Error("ParsePlacement(left) succeeded")
	}
}

func TestNoUIDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, "charm.land") || strings.HasPrefix(dep, "github.com/") && dep != "github.com/charlesrobsampson/osmo/edit" {
			t.Errorf("edit depends on %s", dep)
		}
	}
}

func TestRunInPlaceNewFile(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   edit.Result
		exists bool
	}{
		{"the editor creates it", `printf 'fresh\n' > "$1"`, edit.Result{Text: "fresh\n", Changed: true}, true},
		{"the editor never saves", `true`, edit.Result{Cancelled: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "new.md")
			got, err := edit.Run(context.Background(), edit.Request{Path: path, Editor: fakeEditor(t, tt.script), Getenv: noEnv})
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
			if _, err := os.Stat(path); (err == nil) != tt.exists {
				t.Errorf("file exists = %v, want %v", err == nil, tt.exists)
			}
		})
	}
}
