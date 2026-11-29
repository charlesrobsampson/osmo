package converse

import (
	"io"
	"strings"
)

// turnWriter writes the conversation in the plain text form. A line is held
// until its newline is in, so that a line of speech that reads as a turn marker
// can be told apart from the markers written here.
type turnWriter struct {
	w    io.Writer
	open string // role of the turn being written
	part strings.Builder
}

// begin starts a turn of its own.
func (t *turnWriter) begin(role string) error {
	if err := t.endLine(); err != nil {
		return err
	}
	t.open = role
	_, err := io.WriteString(t.w, "\n=== "+role+" ===\n")
	return err
}

// text adds to the turn of role, starting it unless it is the open one.
func (t *turnWriter) text(role, s string) error {
	if t.open != role {
		if err := t.begin(role); err != nil {
			return err
		}
	}
	return t.add(s)
}

// add writes s to the open turn.
func (t *turnWriter) add(s string) error {
	for {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			t.part.WriteString(s)
			return nil
		}
		t.part.WriteString(s[:i])
		line := t.part.String()
		t.part.Reset()
		if _, err := io.WriteString(t.w, textLine(line)+"\n"); err != nil {
			return err
		}
		s = s[i+1:]
	}
}

func (t *turnWriter) endLine() error {
	if t.part.Len() == 0 {
		return nil
	}
	return t.add("\n")
}

// fenced writes s as a code block, with a fence longer than any run of
// backticks in it.
func (t *turnWriter) fenced(lang, s string) error {
	fence, run := "```", 0
	for _, r := range s {
		if r != '`' {
			run = 0
			continue
		}
		if run++; run >= len(fence) {
			fence += "`"
		}
	}
	return t.add(fence + lang + "\n" + strings.TrimRight(s, "\n") + "\n" + fence + "\n")
}
