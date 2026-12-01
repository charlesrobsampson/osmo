package atomicfile

import (
	"fmt"
	"os"
	"testing"
)

// rapidRoot holds the folders the property test makes, since rapid.T has no
// TempDir; it is removed after the last test.
var rapidRoot string

func TestMain(m *testing.M) {
	var err error
	if rapidRoot, err = os.MkdirTemp("", "osmo-atomicfile-"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(rapidRoot)
	os.Exit(code)
}
