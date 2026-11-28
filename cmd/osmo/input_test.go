package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/state"
)

func TestSelectInput(t *testing.T) {
	tests := []struct {
		name    string
		opts    options
		data    bool
		want    source
		wantErr bool
	}{
		{"path", options{path: "a.md"}, false, source{fromFile, "a.md"}, false},
		{"path beats pipe", options{path: "a.md"}, true, source{fromFile, "a.md"}, false},
		{"dash with pipe", options{path: "-"}, true, source{kind: fromStdin}, false},
		{"dash without pipe", options{path: "-"}, false, source{}, true},
		{"pipe only", options{}, true, source{kind: fromStdin}, false},
		{"nothing", options{}, false, source{}, false},
		{"continue", options{resume: true}, false, source{kind: fromLast}, false},
		{"continue beats pipe", options{resume: true}, true, source{kind: fromLast}, false},
		{"continue with path", options{resume: true, path: "a"}, false, source{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectInput(tt.opts, tt.data)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("got %+v, %v; want %+v, err %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func stdinEnv(text string) *fakeEnv {
	f := newFakeEnv(nil, true)
	f.env.stdin = strings.NewReader(text)
	f.env.stdinData = func() bool { return true }
	f.env.keyboard = func() (io.Reader, error) { return strings.NewReader(""), nil }
	return f
}

func TestReadsPipedStdin(t *testing.T) {
	f := stdinEnv("alpha beta gamma\n")
	s := &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	f.env.store = s
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if v := viewOf(t, f.started); !strings.Contains(v, "alpha") {
		t.Errorf("view lacks the piped text:\n%s", v)
	}
	if f.input == nil {
		t.Error("keys not read from the separate keyboard")
	}
	if _, ok := s.Last(); ok {
		t.Error("piped text became the last document")
	}
	if f.started.Init() != nil {
		t.Error("save timer started for piped text")
	}
}

func TestExplicitDashReadsStdin(t *testing.T) {
	f := stdinEnv("alpha beta\n")
	var out, errb bytes.Buffer
	if code := runWith([]string{"-"}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
}

func TestStdinFailures(t *testing.T) {
	tests := []struct{ name, text, wantErr string }{
		{"empty", "", "nothing to read"},
		{"binary", "ab\x00cd", "unsupported file type"},
		{"invalid utf-8", "ab\xff\xfecd", "unsupported file type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := stdinEnv(tt.text)
			var out, errb bytes.Buffer
			if code := runWith(nil, &out, &errb, f.env); code != 1 {
				t.Errorf("code %d, want 1", code)
			}
			if !strings.Contains(errb.String(), tt.wantErr) || f.runs != 0 {
				t.Errorf("stderr %q, runs %d", errb.String(), f.runs)
			}
		})
	}
}

func TestStdinNoKeyboard(t *testing.T) {
	f := stdinEnv("alpha\n")
	f.env.keyboard = func() (io.Reader, error) { return nil, io.ErrClosedPipe }
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 1 || f.runs != 0 {
		t.Errorf("code %d runs %d", code, f.runs)
	}
}

func TestStdinOverCap(t *testing.T) {
	if testing.Short() {
		t.Skip("allocates 64 MiB")
	}
	f := stdinEnv(strings.Repeat("a ", doc.MaxSize/2+1))
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 1 || !strings.Contains(errb.String(), "larger than") {
		t.Errorf("code %d stderr %q", code, errb.String())
	}
}

func TestContinueWithNoHistory(t *testing.T) {
	f, _ := resumeEnv(t)
	var out, errb bytes.Buffer
	if code := runWith([]string{"-c"}, &out, &errb, f.env); code != 1 {
		t.Errorf("code %d, want 1", code)
	}
	if e := errb.String(); !strings.Contains(e, "no document to continue") || !strings.Contains(e, "osmo <file>") {
		t.Errorf("unhelpful message %q", e)
	}
	if f.runs != 0 {
		t.Error("program started")
	}
}

func TestContinueResumesLastFile(t *testing.T) {
	f, s := resumeEnv(t)
	p := write(t, "a.txt", "alpha beta gamma delta epsilon\n")
	var out, errb bytes.Buffer
	if code := runWith([]string{p}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if got, ok := s.Last(); !ok || got != p {
		t.Fatalf("last %q %v", got, ok)
	}
	if err := s.Save(p, state.Resume{Pos: 3, WPM: 400}); err != nil {
		t.Fatal(err)
	}
	f2 := newFakeEnv(nil, true)
	f2.env.store = s
	if code := runWith([]string{"-c"}, &out, &errb, f2.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if v := viewOf(t, f2.started); !strings.Contains(v, "delta") || !strings.Contains(v, "400") {
		t.Errorf("not resumed:\n%s", v)
	}
}

func TestContinueWhenLastFileGone(t *testing.T) {
	f, s := resumeEnv(t)
	if err := s.SaveLast(filepath.Join(t.TempDir(), "gone.txt")); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{"-c"}, &out, &errb, f.env); code != 1 {
		t.Errorf("code %d, want 1", code)
	}
	if e := errb.String(); !strings.Contains(e, "gone.txt") || !strings.Contains(e, "no longer") {
		t.Errorf("message %q", e)
	}
}

func TestPathErrors(t *testing.T) {
	dir := t.TempDir()
	tests := []struct{ name, path, wantErr string }{
		{"missing", filepath.Join(dir, "none.md"), "cannot read"},
		{"missing says why", filepath.Join(dir, "none.md"), "no such file"},
		{"pdf by name", write(t, "a.pdf", "words"), "unsupported file type (PDF)"},
		{"epub upper case", write(t, "a.EPUB", "words"), "unsupported file type (EPUB)"},
		{"binary content", write(t, "blob", "ab\x00cd"), "unsupported file type"},
		{"binary named txt", write(t, "a.txt", "\x89PNG\r\n\x1a\n\x00"), "unsupported file type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, true)
			var out, errb bytes.Buffer
			if code := runWith([]string{tt.path}, &out, &errb, f.env); code != 1 {
				t.Errorf("code %d, want 1", code)
			}
			if !strings.Contains(errb.String(), tt.wantErr) || f.runs != 0 {
				t.Errorf("stderr %q runs %d", errb.String(), f.runs)
			}
		})
	}
}

func TestTextCutOffMidCharacterIsText(t *testing.T) {
	// A sample boundary may fall inside a multi-byte character.
	text := strings.Repeat("a", doc.SniffBytes-1) + "é words\n"
	f := newFakeEnv(nil, true)
	var out, errb bytes.Buffer
	if code := runWith([]string{write(t, "a.txt", text)}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
}

func TestFilePathStillRemembersLastOnlyWhenOpened(t *testing.T) {
	f, s := resumeEnv(t)
	var out, errb bytes.Buffer
	runWith([]string{filepath.Join(t.TempDir(), "none.txt")}, &out, &errb, f.env)
	if _, ok := s.Last(); ok {
		t.Error("a failed open became the last document")
	}
}

func TestNoKeyboardDoesNotRecordLast(t *testing.T) {
	f, s := resumeEnv(t)
	f.env.keyboard = func() (io.Reader, error) { return nil, io.ErrClosedPipe }
	var out, errb bytes.Buffer
	if code := runWith([]string{write(t, "a.txt", "alpha\n")}, &out, &errb, f.env); code != 1 {
		t.Fatalf("code %d", code)
	}
	if p, ok := s.Last(); ok {
		t.Errorf("recorded %q though the reader never started", p)
	}
}
