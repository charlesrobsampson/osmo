package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestWriteLeavesOnlyTheTarget(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name    string
		hooks   Hooks
		panics  bool
		wantErr bool
		want    string
	}{
		{name: "success", want: "new"},
		{name: "sync fails", hooks: Hooks{Sync: func(*os.File) error { return boom }}, wantErr: true, want: "old"},
		{name: "rename fails", hooks: Hooks{Rename: func(string, string) error { return boom }}, wantErr: true, want: "old"},
		{name: "sync panics", hooks: Hooks{Sync: func(*os.File) error { panic("boom") }}, panics: true, want: "old"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.json")
			os.WriteFile(path, []byte("old"), 0o600)
			var err error
			func() {
				defer func() {
					if r := recover(); (r != nil) != tt.panics {
						t.Fatalf("panic = %v, want %v", r, tt.panics)
					}
				}()
				err = Write(path, []byte("new"), 0o600, tt.hooks)
			}()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if got, _ := os.ReadFile(path); string(got) != tt.want {
				t.Errorf("content = %q, want %q", got, tt.want)
			}
			if n := names(t, dir); len(n) != 1 {
				t.Errorf("folder holds %v, want only a.json", n)
			}
		})
	}
}

func TestSweepStale(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	old := now.Add(-25 * time.Hour)
	young := now.Add(-time.Hour)
	files := map[string]time.Time{
		".osmo-save-1.tmp":  old,
		".osmo-save-2.tmp":  young,
		"osmo-save-3":       old,
		".config-4":         old,
		"notes.tmp":         old,
		".osmo-save-5.json": old,
	}
	dir := t.TempDir()
	for name, mod := range files {
		p := filepath.Join(dir, name)
		os.WriteFile(p, nil, 0o600)
		os.Chtimes(p, mod, mod)
	}
	os.Mkdir(filepath.Join(dir, ".osmo-save-6.tmp"), 0o700)
	os.Chtimes(filepath.Join(dir, ".osmo-save-6.tmp"), old, old)

	n, err := SweepStale(dir, now, 24*time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("removed %d, err %v", n, err)
	}
	if got := names(t, dir); len(got) != len(files) {
		t.Errorf("left %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".osmo-save-1.tmp")); !os.IsNotExist(err) {
		t.Error("stale marked file kept")
	}
}

func TestSweepStaleMissingFolder(t *testing.T) {
	if n, err := SweepStale(filepath.Join(t.TempDir(), "none"), time.Now(), time.Hour); n != 0 || err != nil {
		t.Fatalf("%d %v", n, err)
	}
}

func TestSweepNeverRemovesOtherNames(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rapid.Check(t, func(r *rapid.T) {
		dir, err := os.MkdirTemp(rapidRoot, "case-")
		if err != nil {
			r.Fatal(err)
		}
		name := rapid.StringMatching(`[a-z.\-]{1,20}`).Draw(r, "name")
		if filepath.Base(name) != name || name == "." || name == ".." {
			r.Skip()
		}
		p := filepath.Join(dir, name)
		os.WriteFile(p, nil, 0o600)
		os.Chtimes(p, now.Add(-100*time.Hour), now.Add(-100*time.Hour))
		if _, err := SweepStale(dir, now, 24*time.Hour); err != nil {
			r.Fatal(err)
		}
		_, statErr := os.Stat(p)
		ours := len(name) >= len(tempPrefix)+len(tempSuffix) && name[:len(tempPrefix)] == tempPrefix && name[len(name)-len(tempSuffix):] == tempSuffix
		if !ours && statErr != nil {
			r.Fatalf("%s removed", name)
		}
	})
}
