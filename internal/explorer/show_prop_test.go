package explorer

import (
	"testing"

	"pgregory.net/rapid"
)

func TestPropShowStatesNest(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		k := rapid.SampledFrom([]Kind{Supported, Text, Empty, Other, TooLarge}).Draw(t, "kind")
		if ShowSupported.Includes(k) && !ShowText.Includes(k) {
			t.Fatalf("%v is in supported but not in text", k)
		}
		if ShowText.Includes(k) && !ShowAll.Includes(k) {
			t.Fatalf("%v is in text but not in all", k)
		}
		s := rapid.SampledFrom([]Show{ShowText, ShowAll, ShowSupported}).Draw(t, "show")
		if s.Next().Next().Next() != s {
			t.Fatalf("three presses from %v do not come back", s)
		}
	})
}
