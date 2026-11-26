package keys

const (
	Search     Action = "search"
	SearchNext Action = "search_next"
	SearchPrev Action = "search_prev"
)

func init() {
	Register(Feature{Name: "search", Bindings: []Binding{
		{"/", Search},
		{"n", SearchNext},
		{"N", SearchPrev},
	}})
}
