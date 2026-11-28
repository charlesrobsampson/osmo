package tui

import tea "charm.land/bubbletea/v2"

const docNoteExt = "docnote"

// The document's own remark, such as a fallback to plain text, stays on the status
// row until the first key. Nothing is saved, so it comes back with the document.
func init() {
	register(feature{name: "docnote",
		key: func(m Model, _ tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			setExt(&m, docNoteExt, true)
			return m, nil, false
		},
		status: func(m Model) (string, string) {
			if ext[bool](m, docNoteExt) {
				return "", ""
			}
			return "", m.doc.Note()
		},
	})
}
