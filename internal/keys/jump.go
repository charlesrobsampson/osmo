package keys

const (
	Top         Action = "top"
	Bottom      Action = "bottom"
	HeadingPrev Action = "heading_prev"
	HeadingNext Action = "heading_next"
	Percent     Action = "percent" // jumps to the typed count as a percent of the document
)

func init() {
	Register(Feature{Name: "jump", Bindings: []Binding{
		{"g g", Top},
		{"G", Bottom},
		{"w", HeadingPrev},
		{"e", HeadingNext},
		{"%", Percent},
	}})
}
