package keys

const (
	HoldForward Action = "hold_forward"
	HoldBack    Action = "hold_back"
)

func init() {
	Register(Feature{Name: "hold", Bindings: []Binding{
		{"j", HoldForward},
		{"k", HoldBack},
	}})
}
