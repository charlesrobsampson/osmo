package keys

const (
	Top         Action = "top"
	Bottom      Action = "bottom"
	HeadingPrev Action = "heading_prev"
	HeadingNext Action = "heading_next"
	Percent     Action = "percent" // jumps to the typed count as a percent of the document

	HeadingParent      Action = "heading_parent"       // the heading the current section sits under
	HeadingSiblingNext Action = "heading_sibling_next" // the next section at the same level in the same parent
	HeadingSiblingPrev Action = "heading_sibling_prev"
	HeadingGroupNext   Action = "heading_group_next" // the next section at the parent's level, leaving the group
	HeadingGroupPrev   Action = "heading_group_prev"
)

func init() {
	Register(Feature{Name: "jump", Bindings: []Binding{
		{"g g", Top},
		{"G", Bottom},
		{"w", HeadingPrev},
		{"e", HeadingNext},
		{"%", Percent},
		{"g u", HeadingParent},
		{"}", HeadingSiblingNext},
		{"{", HeadingSiblingPrev},
		{"g }", HeadingGroupNext},
		{"g {", HeadingGroupPrev},
	}})
}
