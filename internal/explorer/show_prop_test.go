package explorer

import (
	"testing"

	"github.com/charlesrobsampson/osmo/doc"

	"pgregory.net/rapid"
)

func TestPropShowStatesNest(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		k := rapid.SampledFrom([]doc.Kind{doc.Supported, doc.Text, doc.Empty, doc.Other, doc.TooLarge, doc.JSON, doc.Book}).Draw(t, "kind")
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
