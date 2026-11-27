package tui

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestStatusGolden(t *testing.T) {
	cases := []struct {
		name    string
		heading string
		wpm     int
		pct     int
		left    time.Duration
	}{
		{"heading", "Chapter One", 300, 42, 83 * time.Second},
		{"no heading", "", 300, 0, 0},
		{"long heading", "A very long chapter title that does not fit", 450, 7, 3725 * time.Second},
		{"wide heading", "第一章　はじめに　第一章　はじめに", 300, 100, 0},
		{"end", "Epilogue", 300, 100, 0},
	}
	var b strings.Builder
	for _, c := range cases {
		for _, w := range []int{80, 40, 20, 12} {
			fmt.Fprintf(&b, "%s @%d\n|%s|\n|%s|\n", c.name, w,
				sectionRow(c.heading, w), progressRow(c.wpm, c.pct, c.left, 0, w))
		}
	}
	golden(t, "testdata/status.golden", b.String())
}

func golden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs; run with -update to accept.\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

func TestStatusNeverExceedsWidth(t *testing.T) {
	for w := 0; w < 100; w++ {
		for _, h := range []string{"", "Intro", "第一章　はじめに　第一章　はじめに", strings.Repeat("long ", 30)} {
			for _, s := range []string{sectionRow(h, w), progressRow(1234, 100, 100*time.Hour, 0, w)} {
				if got := cellWidth(s); got > w {
					t.Fatalf("width %d heading %q: row is %d cells: %q", w, h, got, s)
				}
			}
		}
	}
}

func TestFormatLeft(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{0, "0:00"}, {time.Millisecond, "0:01"}, {59 * time.Second, "0:59"},
		{83 * time.Second, "1:23"}, {3725 * time.Second, "1:02:05"}, {-time.Second, "0:00"},
	} {
		if got := formatLeft(c.d); got != c.want {
			t.Errorf("formatLeft(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestPercent(t *testing.T) {
	for _, c := range []struct{ pos, n, want int }{
		{0, 0, 0}, {0, 10, 0}, {1, 3, 33}, {5, 10, 50}, {10, 10, 100}, {11, 10, 100},
	} {
		if got := percent(c.pos, c.n); got != c.want {
			t.Errorf("percent(%d,%d) = %d, want %d", c.pos, c.n, got, c.want)
		}
	}
}

func TestHeadingAt(t *testing.T) {
	m, e, _ := newTestMD(t, "intro words\n\n# One\n\nalpha beta\n\n## Two\n\ngamma\n")
	for _, c := range []struct {
		pos  int
		want string
	}{{0, ""}, {1, ""}, {2, "One"}, {3, "One"}, {4, "One"}, {5, "Two"}, {6, "Two"}, {99, "Two"}} {
		e.Seek(c.pos)
		if got := m.headingAt(e.Pos()); got != c.want {
			t.Errorf("pos %d: heading %q, want %q", e.Pos(), got, c.want)
		}
	}
}

func TestViewHasThreeStatusRows(t *testing.T) {
	m, e, _ := newTestMD(t, "intro\n\n# Title\n\nalpha beta gamma\n")
	section, progress, message := statusLines(m)
	if strings.TrimSpace(section) != "" || !contains(progress, "60 wpm") || strings.TrimSpace(message) != "" {
		t.Errorf("before the first heading: section %q, progress %q, message %q", section, progress, message)
	}
	e.Seek(2)
	section, progress, message = statusLines(m)
	if strings.TrimSpace(message) != "" {
		t.Errorf("message row %q, want blank", message)
	}
	if section != "Title" {
		t.Errorf("section row %q, want Title", section)
	}
	for _, want := range []string{"60 wpm", "%", "left"} {
		if !contains(progress, want) || contains(section, want) {
			t.Errorf("progress %q / section %q: %q misplaced", progress, section, want)
		}
	}
}

func TestRenderIsAlwaysHeightLines(t *testing.T) {
	m, _, _ := newTestMD(t, "# Title\n\nalpha beta gamma\n")
	for h := 1; h <= 30; h++ {
		for _, w := range []int{1, 5, 12, 40, 100} {
			lines := strings.Split(resize(t, m, w, h).Render(), "\n")
			if len(lines) != h {
				t.Fatalf("%dx%d: %d lines", w, h, len(lines))
			}
			for _, l := range lines {
				if cellWidth(l) > w {
					t.Fatalf("%dx%d: line %q too wide", w, h, l)
				}
			}
		}
	}
}

func TestSectionRowNeedsFiveRows(t *testing.T) {
	m, e, _ := newTestMD(t, "# Title\n\nalpha beta gamma\n")
	e.Seek(1)
	for _, tc := range []struct {
		height  int
		section bool
	}{{3, false}, {4, false}, {5, true}, {6, true}} {
		sized := resize(t, m, 40, tc.height)
		if lines := screenLines(sized); len(lines) != tc.height || !contains(progressLine(sized), "wpm") {
			t.Fatalf("height %d: %d lines, progress %q", tc.height, len(lines), progressLine(sized))
		}
		if section, _, _ := statusLines(sized); (strings.TrimSpace(section) == "Title") != tc.section {
			t.Errorf("height %d: section row shown %v, want %v", tc.height, !tc.section, tc.section)
		}
	}
}
