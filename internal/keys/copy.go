package keys

const (
	CopyWord      Action = "copy_word"
	CopySentence  Action = "copy_sentence"
	CopyParagraph Action = "copy_paragraph"
	CopySection   Action = "copy_section"
)

func init() {
	Register(Feature{Name: "copy", Bindings: []Binding{
		{"y w", CopyWord},
		{"y y", CopySentence},
		{"y p", CopyParagraph},
		{"y s", CopySection},
	}})
}
