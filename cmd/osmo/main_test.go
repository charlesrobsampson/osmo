package main

import (
	"bytes"
	"testing"
)

func TestRunPrintsVersion(t *testing.T) {
	var out bytes.Buffer
	run(&out)
	if got, want := out.String(), "osmo "+version+"\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
