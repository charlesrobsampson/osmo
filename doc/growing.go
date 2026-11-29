package doc

import (
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Growing is a document that gains words while it is read, as when an agent
// writes a turn. One goroutine appends and any number read: Snapshot hands out
// an ordinary Document, which never changes, so a reader keeps working on the
// words it has while more arrive. The zero Growing is empty, open and ready to
// use, and is safe for concurrent use.
//
// Text is read as ParseText reads it, so once Close is called the last snapshot
// is the document ParseText makes of everything appended, however it was cut
// into chunks. Until then a word is shown only when it is complete (followed by
// white space), so half of a word is never read, and the last sentence and
// paragraph may still be extended by what comes next.
type Growing struct {
	mu     sync.Mutex
	d      Document // complete paragraphs and the sections added so far
	tail   string   // text of the paragraph still arriving, with its partial last line
	closed bool
}

// Append adds text after what is there, in the last section. It does nothing
// once the document is closed.
func (g *Growing) Append(text string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return
	}
	g.tail += text
	g.commitParagraphs()
}

// Section starts a level-1 section titled title. The title is a heading and not
// a word, as for Builder.Section; the words appended next belong to it. It does
// nothing once the document is closed.
func (g *Growing) Section(title string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return
	}
	g.flush()
	g.d.headings = append(g.d.headings, Heading{Level: 1, Title: title, Pos: len(g.d.words), Parent: -1})
}

// Close ends the document: no more words come, Snapshot is complete and its
// Open is false. Closing twice is the same as once.
func (g *Growing) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.flush()
	g.closed = true
}

// Snapshot is the document as it is now. It is never changed afterwards, so it
// may be kept and read from any goroutine; Open says whether more may come.
func (g *Growing) Snapshot() *Document {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := Document{
		words:      slices.Clip(g.d.words),
		sentences:  slices.Clip(g.d.sentences),
		paragraphs: slices.Clip(g.d.paragraphs),
		headings:   slices.Clip(g.d.headings),
		blocks:     slices.Clip(g.d.blocks),
		open:       !g.closed,
	}
	text := normalizeNewlines(g.tail)
	if !g.closed {
		text = completeWords(text)
	}
	s.addParagraph(strings.ToValidUTF8(text, "�"))
	return &s
}

// commitParagraphs moves the paragraphs the tail has finished (those followed
// by a blank line) into the document.
func (g *Growing) commitParagraphs() {
	text := g.tail
	held := ""
	if strings.HasSuffix(text, "\r") { // the "\n" of a CRLF may come in the next chunk
		text, held = text[:len(text)-1], "\r"
	}
	lines := strings.Split(normalizeNewlines(text), "\n")
	var para []string
	for _, line := range lines[:len(lines)-1] {
		if strings.TrimSpace(line) != "" {
			para = append(para, line)
		} else if len(para) > 0 {
			g.d.addParagraph(strings.ToValidUTF8(strings.Join(para, "\n"), "�"))
			para = nil
		}
	}
	rest := append(para, lines[len(lines)-1])
	g.tail = strings.Join(rest, "\n") + held
}

func (g *Growing) flush() {
	g.d.addParagraph(strings.ToValidUTF8(normalizeNewlines(g.tail), "�"))
	g.tail = ""
}

// normalizeNewlines works on bytes, so a character cut between two chunks is
// whole again when the rest comes; it is made valid only where it is read.
func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// completeWords cuts off a last word that has no white space after it yet.
func completeWords(s string) string {
	end := strings.LastIndexFunc(s, unicode.IsSpace)
	if end < 0 {
		return ""
	}
	return s[:end]
}
