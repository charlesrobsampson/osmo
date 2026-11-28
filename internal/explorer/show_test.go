package explorer

import (
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
)

func TestShowIncludes(t *testing.T) {
	kinds := []doc.Kind{doc.Supported, doc.Text, doc.Empty, doc.Other, doc.TooLarge, doc.JSON, doc.Book}
	tests := []struct {
		show Show
		want []doc.Kind
	}{
		{ShowSupported, []doc.Kind{doc.Supported, doc.Book}},
		{ShowText, []doc.Kind{doc.Supported, doc.Text, doc.Empty, doc.JSON, doc.Book}},
		{ShowAll, kinds},
	}
	for _, tt := range tests {
		t.Run(tt.show.String(), func(t *testing.T) {
			var got []doc.Kind
			for _, k := range kinds {
				if tt.show.Includes(k) {
					got = append(got, k)
				}
			}
			if len(got) != len(tt.want) {
				t.Fatalf("shows %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("shows %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestShowCycle(t *testing.T) {
	tests := []struct{ from, want Show }{
		{ShowText, ShowAll},
		{ShowAll, ShowSupported},
		{ShowSupported, ShowText},
	}
	for _, tt := range tests {
		if got := tt.from.Next(); got != tt.want {
			t.Errorf("%v.Next() = %v, want %v", tt.from, got, tt.want)
		}
	}
	if (Show(0)) != ShowText {
		t.Error("the zero Show is not text, the default")
	}
}
