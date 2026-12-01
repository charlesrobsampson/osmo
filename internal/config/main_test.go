package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// rapidRoot holds the folders the property tests make: rapid.T has no
// TempDir, so one folder per run is removed after the last test.
var rapidRoot string

func countSaveTemps() int {
	entries, _ := filepath.Glob(filepath.Join(os.TempDir(), "osmo-save-*"))
	return len(entries)
}

func TestMain(m *testing.M) {
	before := countSaveTemps()
	var err error
	if rapidRoot, err = os.MkdirTemp("", "osmo-save-"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(rapidRoot)
	if after := countSaveTemps(); after != before && code == 0 {
		fmt.Fprintf(os.Stderr, "tests left %d osmo-save-* entries in the temp folder, were %d\n", after, before)
		code = 1
	}
	os.Exit(code)
}
