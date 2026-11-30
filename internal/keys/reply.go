package keys

// Reply opens the editor on the turn the reader is in and appends what is written
// to the followed conversation file. It is not r, which is mode.
const Reply Action = "reply"

// The actions of a conversation with an agent (osmo agent): a short reply in
// the prompt, and the steering of the agent. None of them does anything in a
// conversation without an agent.
const (
	ReplyInline Action = "reply_inline"
	CycleMode   Action = "cycle_mode"
	SetModel    Action = "set_model"
	Interrupt   Action = "interrupt"
)

func init() {
	Register(Feature{Name: "reply", Bindings: []Binding{{"a", Reply}}})
	Register(Feature{Name: "agent", Bindings: []Binding{{"I", ReplyInline}, {"P", CycleMode}, {"O", SetModel}, {"H", Interrupt}}})
}
