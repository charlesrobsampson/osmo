package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestTemplate(t *testing.T) {
	text := Template()
	got, err := Parse([]byte(text))
	if err != nil {
		t.Fatalf("template does not load: %v", err)
	}
	if got != Default() {
		t.Errorf("template is not the defaults: %+v", got)
	}
	for _, o := range options {
		leaf := o.key[strings.LastIndex(o.key, ".")+1:]
		if !strings.Contains(text, `"`+leaf+`":`) {
			t.Errorf("template has no %s", o.key)
		}
		if !strings.Contains(text, strings.Fields(o.doc)[0]) {
			t.Errorf("template does not explain %s", o.key)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if len(line) > 80 {
			t.Errorf("line too long: %q", line)
		}
	}
}

func TestInit(t *testing.T) {
	t.Run("creates the directories and a loadable file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "a", "b", "config.json")
		if err := Init(path); err != nil {
			t.Fatal(err)
		}
		got, err := Load(path)
		if err != nil || got != Default() {
			t.Fatalf("Load = %+v, %v", got, err)
		}
		assertNoTemp(t, filepath.Dir(path), "config.json")
	})

	refuse := []struct {
		name  string
		setup func(t *testing.T, path string)
	}{
		{"a file", func(t *testing.T, path string) { writeFile(t, path, "{\"wpm\": 5}\n") }},
		{"an empty file", func(t *testing.T, path string) { writeFile(t, path, "") }},
		{"a directory", func(t *testing.T, path string) {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"a dangling symlink", func(t *testing.T, path string) {
			if err := os.Symlink(filepath.Join(filepath.Dir(path), "nowhere"), path); err != nil {
				t.Skip("no symlinks here")
			}
		}},
	}
	for _, tt := range refuse {
		t.Run("refuses to overwrite "+tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			tt.setup(t, path)
			before, _ := os.Lstat(path)
			err := Init(path)
			if !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), path) {
				t.Fatalf("err = %v, want ErrExists naming the file", err)
			}
			after, _ := os.Lstat(path)
			if before.Mode() != after.Mode() || before.Size() != after.Size() {
				t.Error("existing file changed")
			}
			assertNoTemp(t, filepath.Dir(path), "config.json")
		})
	}

	t.Run("keeps an existing file's bytes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		writeFile(t, path, "{\"wpm\": 5}\n")
		_ = Init(path)
		if b, _ := os.ReadFile(path); string(b) != "{\"wpm\": 5}\n" {
			t.Errorf("file is now %q", b)
		}
	})

	t.Run("only one of many racing inits wins", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		var wg sync.WaitGroup
		errs := make([]error, 8)
		for i := range errs {
			wg.Add(1)
			go func() { defer wg.Done(); errs[i] = Init(path) }()
		}
		wg.Wait()
		wins := 0
		for _, err := range errs {
			switch {
			case err == nil:
				wins++
			case !errors.Is(err, ErrExists):
				t.Errorf("unexpected error %v", err)
			}
		}
		if wins != 1 {
			t.Errorf("%d inits won, want 1", wins)
		}
		assertNoTemp(t, filepath.Dir(path), "config.json")
	})
}

func TestInitFailures(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name string
		fsys func() files
		want string // file left at the target: "" none, "template" the full text
		err  error
	}{
		{"sync fails", func() files { f := osFiles(); f.sync = func(*os.File) error { return boom }; return f }, "", boom},
		{"link fails", func() files { f := osFiles(); f.link = func(string, string) error { return boom }; return f }, "template", nil},
		{"link unsupported falls back", func() files {
			f := osFiles()
			f.link = func(string, string) error { return errors.ErrUnsupported }
			return f
		}, "template", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			err := initFile(path, Template(), tt.fsys())
			if tt.err != nil && !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if tt.err == nil && err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(path)
			if string(b) != map[string]string{"": "", "template": Template()}[tt.want] {
				t.Errorf("target holds %d bytes", len(b))
			}
			assertNoTemp(t, filepath.Dir(path), "config.json")
		})
	}

	t.Run("a failed publish leaves an existing file alone", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		writeFile(t, path, "{}")
		f := osFiles()
		f.link = func(string, string) error { return boom }
		_ = initFile(path, Template(), f)
		if b, _ := os.ReadFile(path); string(b) != "{}" {
			t.Errorf("file is now %q", b)
		}
	})
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// assertNoTemp fails if dir holds anything besides want.
func assertNoTemp(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		ok := false
		for _, w := range want {
			ok = ok || e.Name() == w
		}
		if !ok {
			t.Errorf("stray file %s", e.Name())
		}
	}
}
