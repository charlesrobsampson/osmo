package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// copiedMsg is the answer of a copy command.
type copiedMsg struct {
	owner *timing.Engine
	words int
	err   error
}

const copyExt = "copy"

// copyNote is the status row's message about the last copy, until the next key.
func copyNote(m Model) string { return ext[string](m, copyExt) }

func (m Model) copied(msg copiedMsg) Model {
	note := fmt.Sprintf("copied: %d words", msg.words)
	switch {
	case msg.err != nil:
		note = "copy failed: " + msg.err.Error()
	case msg.words == 1:
		note = "copied: 1 word"
	}
	setExt(&m, copyExt, note)
	return m
}

// spanText is the words of span with a blank line between paragraphs. With
// blocks, the blocks of the span come in place as raw Markdown. A block sits
// before the word at its Pos, so it belongs to the span that holds the word
// before it; the first span also takes a block before the first word.
func (m Model) spanText(span doc.Span, blocks bool) string {
	var parts []string
	var para []string
	endPara := func() {
		if len(para) > 0 {
			parts = append(parts, strings.Join(para, " "))
			para = nil
		}
	}
	next := 0 // index of the next block
	emitBlocks := func(pos int) {
		for ; next < m.doc.BlockCount(); next++ {
			b, _ := m.doc.Block(next)
			if b.Pos > pos {
				break
			}
			if !blocks || b.Pos < span.Start || (b.Pos == span.Start && span.Start > 0) {
				continue
			}
			endPara()
			raw := b.Raw
			if b.Kind == doc.BlockCode || b.Kind == doc.BlockDiagram {
				raw = "```" + b.Lang + "\n" + strings.TrimSuffix(raw, "\n") + "\n```"
			}
			parts = append(parts, raw)
		}
	}
	for i := span.Start; i < span.End; i++ {
		emitBlocks(i)
		w, _ := m.doc.Word(i)
		if prev, _ := m.doc.Word(i - 1); i > span.Start && w.Paragraph != prev.Paragraph {
			endPara()
		}
		para = append(para, w.Text)
	}
	emitBlocks(span.End)
	endPara()
	return strings.Join(parts, "\n\n")
}

// copyText hands text to the sink in a command. A failure only shows in the
// status row; the reader goes on.
func (m *Model) copyText(text string, words int) tea.Cmd {
	if clip := m.opts.Clipboard; clip != nil {
		owner := m.engine
		return tea.Sequence(clip(text), func() tea.Msg { return copiedMsg{owner: owner, words: words} })
	}
	if m.opts.Copy == nil {
		setExt(m, copyExt, "copy unavailable")
		return nil
	}
	send, owner := m.opts.Copy, m.engine
	return func() tea.Msg { return copiedMsg{owner: owner, words: words, err: send(text)} }
}

// copySpan copies the words of span, and with blocks the blocks inside it.
func (m *Model) copySpan(span doc.Span, blocks bool) tea.Cmd {
	if span.Start < 0 || span.End <= span.Start {
		return nil
	}
	return m.copyText(m.spanText(span, blocks), span.End-span.Start)
}

// copyShown copies what peek shows, at the level it shows.
func (m *Model) copyShown() tea.Cmd {
	if span, wrapped := m.peekSpan(); wrapped {
		return m.copySpan(span, m.peek.level == peekSection)
	}
	span, _ := m.doc.Sentence(m.peek.sent)
	return m.copySpan(span, false)
}

func init() {
	register(feature{name: "copy",
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if copyNote(m) != "" {
				setExt(&m, copyExt, "")
			}
			if m.peek.open && !helpOpen(m) && keyName(msg) == "y" {
				cmd := m.copyShown()
				return m, cmd, true
			}
			return m, nil, false
		},
		status: func(m Model) (string, string) { return "", copyNote(m) },
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.CopyWord: func(m *Model) tea.Cmd {
				pos := m.peekWord()
				return m.copySpan(doc.Span{Start: pos, End: pos + 1}, false)
			},
			keys.CopySentence: func(m *Model) tea.Cmd {
				i, _ := m.doc.SentenceOf(m.peekWord())
				span, _ := m.doc.Sentence(i)
				return m.copySpan(span, false)
			},
			keys.CopyParagraph: func(m *Model) tea.Cmd {
				i, _ := m.doc.ParagraphOf(m.peekWord())
				span, _ := m.doc.Paragraph(i)
				return m.copySpan(span, false)
			},
			keys.CopySection: func(m *Model) tea.Cmd {
				if m.doc.HeadingCount() == 0 {
					setExt(m, copyExt, "no sections")
					return nil
				}
				return m.copySpan(m.sectionSpan(m.peekWord()), true)
			},
		}})
}
