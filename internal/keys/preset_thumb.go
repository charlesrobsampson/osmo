package keys

// thumb puts what a reading thumb needs on space, the arrows and the bottom
// row. Everything else keeps its home key. It pairs with click-to-play, which a
// preset cannot switch on: set it in the config or with OSMO_CLICK_PLAY.
func thumb() map[Action][]string {
	return map[Action][]string{
		SentencePrev: {"left"},
		SentenceNext: {"right"},
		Faster:       {"up"},
		Slower:       {"down"},
		HoldBack:     {"b"},
		HoldForward:  {"n"},
		BlockView:    {"B"},
		SearchNext:   {"enter"},
		SearchPrev:   {"N"},
	}
}
