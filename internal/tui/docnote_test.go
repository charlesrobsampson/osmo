package tui

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
)

func TestDocumentNoteShowsOnceUntilAKey(t *testing.T) {
	d, err := doc.Read(strings.NewReader("{\n\"a\" 1}"), "x.json", doc.FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := newTestDoc(t, d)
	want := "not valid JSON, reading as text (line 2)"
	if got := statusRow(m); got != want {
		t.Fatalf("status %q, want %q", got, want)
	}
	m, _ = send(t, m, press('j'))
	if got := statusRow(m); got != "" {
		t.Errorf("status after a key %q, want it blank", got)
	}
}

func TestNoNoteNoMessage(t *testing.T) {
	m, _, _ := newTest(t, "one two three")
	if got := statusRow(m); got != "" {
		t.Errorf("status %q, want it blank", got)
	}
}
