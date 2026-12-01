package keys

const (
	DecisionNext Action = "decision_next" // jumps to the next turn that needs a decision, wrapping round
	DecisionPrev Action = "decision_prev"

	TimestampsToggle Action = "timestamps_toggle" // shows or hides when each turn was said
)

func init() {
	Register(Feature{Name: "follow", Bindings: []Binding{
		{"]", DecisionNext},
		{"[", DecisionPrev},
	}})
	Register(Feature{Name: "timestamps", Bindings: []Binding{{"g m", TimestampsToggle}}})
}
