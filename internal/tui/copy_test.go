package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"
)

// clipboard is an in-memory sink that keeps what it was given.
type clipboard struct {
	got []string
	err error
}

func (c *clipboard) copy(text string) error {
	c.got = append(c.got, text)
	return c.err
}

// yank sends keys one at a time, running every command the model returns, and
// answers with the model after the last one.
func yank(m Model, keys ...tea.KeyPressMsg) Model {
	for _, k := range keys {
		next, cmd := m.Update(k)
		m = next.(Model)
		if cmd != nil {
			next, _ = m.Update(cmd())
			m = next.(Model)
		}
	}
	return m
}

func keysOf(s string) []tea.KeyPressMsg {
	var out []tea.KeyPressMsg
	for _, r := range s {
		out = append(out, press(r))
	}
	return out
}

func statusRow(m Model) string {
	lines := strings.Split(m.Render(), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

const copyMD = "# One\n\nAlpha beta. Gamma delta.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\nEpsilon zeta.\n\n## Two\n\n```go\nx := 1\n```\n\nEta theta.\n\n```mermaid\ngraph TD\n```\n"

func TestCopySpans(t *testing.T) {
	tests := []struct {
		name   string
		md     bool
		text   string
		at     string
		keys   string
		want   string
		status string
	}{
		{"word", false, peekText, "zebra", "yw", "zebra", "copied: 1 word"},
		{"sentence", false, peekText, "zebra", "yy", "Jumped over zebra today.", "copied: 4 words"},
		{"sentence, a heading", true, peekText, "Alpha", "yy", "Alpha", "copied: 1 word"},
		{"paragraph", false, peekText, "zebra", "yp", "The quick brown fox. Jumped over zebra today. Then it slept.", "copied: 11 words"},
		{"paragraph, last word", false, peekText, "soon.", "yp", "Beta opens with words. Beta ends soon.", "copied: 7 words"},
		{"section", true, peekText, "zebra", "ys",
			"Alpha\n\nThe quick brown fox. Jumped over zebra today. Then it slept.\n\nSecond paragraph here. It has two sentences.",
			"copied: 19 words"},
		{"section, last", true, peekText, "soon.", "ys", "Beta\n\nBeta opens with words. Beta ends soon.", "copied: 8 words"},
		{"section keeps a table in place", true, copyMD, "beta.", "ys",
			"One\n\nAlpha beta. Gamma delta.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\nEpsilon zeta.",
			"copied: 7 words"},
		{"section puts code back in its fence", true, copyMD, "Two", "ys",
			"Two\n\n```go\nx := 1\n```\n\nEta theta.\n\n```mermaid\ngraph TD\n```",
			"copied: 3 words"},
		{"paragraph holds no blocks", true, copyMD, "Epsilon", "yp", "Epsilon zeta.", "copied: 2 words"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			build := newTest
			if tc.md {
				build = newTestMD
			}
			m, _, _ := build(t, tc.text)
			var cb clipboard
			m.opts.Copy = cb.copy
			m = seek(t, m, tc.at)
			m = yank(m, keysOf(tc.keys)...)
			if len(cb.got) != 1 || cb.got[0] != tc.want {
				t.Fatalf("copied %q, want %q", cb.got, tc.want)
			}
			if got := statusRow(m); got != tc.status {
				t.Errorf("status %q, want %q", got, tc.status)
			}
		})
	}
}

func TestCopyOutsideASection(t *testing.T) {
	m, _, _ := newTest(t, "One two three. Four five.\n")
	var cb clipboard
	m.opts.Copy = cb.copy
	m = yank(m, keysOf("ys")...)
	if len(cb.got) != 0 || statusRow(m) != "no sections" {
		t.Errorf("copied %q, status %q", cb.got, statusRow(m))
	}
}

func TestCopyEmptyDocument(t *testing.T) {
	m, _, _ := newTest(t, "")
	var cb clipboard
	m.opts.Copy = cb.copy
	for _, k := range []string{"yw", "yy", "yp"} {
		m = yank(m, keysOf(k)...)
	}
	if len(cb.got) != 0 {
		t.Errorf("copied %q from nothing", cb.got)
	}
}

func TestCopyInPeek(t *testing.T) {
	tests := []struct {
		name   string
		keys   string
		want   string
		status string
	}{
		{"sentence", "dy", "Jumped over zebra today.", "copied: 4 words"},
		{"next sentence", "dly", "Then it slept.", "copied: 3 words"},
		{"previous sentence", "dhy", "The quick brown fox.", "copied: 4 words"},
		{"paragraph", "ddy", "The quick brown fox. Jumped over zebra today. Then it slept.", "copied: 11 words"},
		{"section", "dddy", "Alpha\n\nThe quick brown fox. Jumped over zebra today. Then it slept.\n\nSecond paragraph here. It has two sentences.", "copied: 19 words"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, e, _ := newTestMD(t, peekText)
			var cb clipboard
			m.opts.Copy = cb.copy
			m = seek(t, m, "zebra")
			pos := e.Pos()
			m = yank(m, keysOf(tc.keys)...)
			if len(cb.got) != 1 || cb.got[0] != tc.want {
				t.Fatalf("copied %q, want %q", cb.got, tc.want)
			}
			if got := statusRow(m); got != tc.status {
				t.Errorf("status %q, want %q", got, tc.status)
			}
			if !m.peek.open || e.Pos() != pos {
				t.Errorf("peek open %v, position %d, want open at %d", m.peek.open, e.Pos(), pos)
			}
		})
	}
}

func TestCopyInPeekSectionKeepsBlocks(t *testing.T) {
	m, _, _ := newTestMD(t, copyMD)
	var cb clipboard
	m.opts.Copy = cb.copy
	m = seek(t, m, "Two")
	yank(m, keysOf("dddy")...)
	want := "Two\n\n```go\nx := 1\n```\n\nEta theta.\n\n```mermaid\ngraph TD\n```"
	if len(cb.got) != 1 || cb.got[0] != want {
		t.Fatalf("copied %q, want %q", cb.got, want)
	}
}

func TestCopyFailureAndMissingSink(t *testing.T) {
	t.Run("failing sink", func(t *testing.T) {
		m, e, _ := newTest(t, peekText)
		m.opts.Copy = (&clipboard{err: errors.New("no clipboard")}).copy
		m = yank(m, keysOf("yw")...)
		if got := statusRow(m); got != "copy failed: no clipboard" {
			t.Errorf("status %q", got)
		}
		m, _ = send(t, m, press(' '))
		if !m.Playing() || e.Pos() != 0 {
			t.Errorf("reader stopped after a failed copy: playing %v", m.Playing())
		}
	})
	t.Run("no sink", func(t *testing.T) {
		m, _, _ := newTest(t, peekText)
		m = yank(m, keysOf("yw")...)
		if got := statusRow(m); got != "copy unavailable" {
			t.Errorf("status %q", got)
		}
	})
}

func TestCopyMessageClearsOnNextKey(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	var cb clipboard
	m.opts.Copy = cb.copy
	m = yank(m, keysOf("yw")...)
	m = yank(m, press('x'))
	if got := statusRow(m); strings.HasPrefix(got, "copied") {
		t.Errorf("status still %q", got)
	}
}

func TestCopyNeedsASecondKey(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	var cb clipboard
	m.opts.Copy = cb.copy
	yank(m, keysOf("yz")...)
	if len(cb.got) != 0 {
		t.Errorf("copied %q", cb.got)
	}
}

func TestCopyDoesNotMoveOrStopTheReader(t *testing.T) {
	m, e, _ := newTest(t, peekText)
	var cb clipboard
	m.opts.Copy = cb.copy
	m = seek(t, m, "zebra")
	m, _ = send(t, m, press(' '))
	pos := e.Pos()
	m = yank(m, keysOf("yw")...)
	if !m.Playing() || e.Pos() != pos {
		t.Errorf("playing %v at %d, want playing at %d", m.Playing(), e.Pos(), pos)
	}
}

func TestCopyStatusIsTheSameWithoutColor(t *testing.T) {
	for _, color := range []bool{false, true} {
		m, _, _ := newTest(t, peekText)
		m.opts.Color = color
		m.opts.Copy = (&clipboard{}).copy
		m = seek(t, m, "zebra")
		m = yank(m, keysOf("yy")...)
		if !strings.Contains(m.Render(), "copied: 4 words") {
			t.Errorf("color %v: no message in\n%s", color, m.Render())
		}
	}
}

func TestCopyNestsSpansProperty(t *testing.T) {
	outer := t
	rapid.Check(t, func(t *rapid.T) {
		sentences := rapid.SliceOfN(rapid.StringMatching(`[A-Z][a-z]{1,6}( [a-z]{1,6}){0,5}\.`), 1, 12).Draw(t, "sentences")
		var sb strings.Builder
		for i, s := range sentences {
			sb.WriteString(s)
			if rapid.Bool().Draw(t, "paragraph break") && i < len(sentences)-1 {
				sb.WriteString("\n\n")
			} else {
				sb.WriteString(" ")
			}
		}
		m, e, _ := newTest(outer, sb.String())
		pos := rapid.IntRange(0, m.doc.WordCount()-1).Draw(t, "position")
		e.Seek(pos)

		copyAt := func(keys string) string {
			var cb clipboard
			m.opts.Copy = cb.copy
			yank(m, keysOf(keys)...)
			if len(cb.got) != 1 {
				t.Fatalf("%s copied %d times", keys, len(cb.got))
			}
			return cb.got[0]
		}
		word, sentence, paragraph := copyAt("yw"), copyAt("yy"), copyAt("yp")
		if word != m.doc.Words[pos].Text {
			t.Fatalf("word %q, want %q", word, m.doc.Words[pos].Text)
		}
		if !strings.Contains(sentence, word) || !strings.Contains(paragraph, sentence) {
			t.Fatalf("not nested: word %q, sentence %q, paragraph %q", word, sentence, paragraph)
		}
	})
}
