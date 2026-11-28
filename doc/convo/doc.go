// Package convo reads agent conversations, as text with turn markers or as JSON
// lines, into a doc.Document whose turns are level-1 sections. The text of a turn is
// read as Markdown, and its headings nest under the turn. The format is
// documented in docs/conversation-format.md. Parse reads a whole conversation; a
// Follower reads one that is still being written.
package convo
