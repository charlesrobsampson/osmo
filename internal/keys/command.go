package keys

const Command Action = "command"

func init() {
	Register(Feature{Name: "prompt", Bindings: []Binding{
		{":", Command},
	}})
}
