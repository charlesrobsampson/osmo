package keys

const (
	DecisionNext Action = "decision_next" // jumps to the next turn that needs a decision, wrapping round
	DecisionPrev Action = "decision_prev"
)

func init() {
	Register(Feature{Name: "follow", Bindings: []Binding{
		{"]", DecisionNext},
		{"[", DecisionPrev},
	}})
}
