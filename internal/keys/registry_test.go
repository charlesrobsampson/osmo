package keys

import (
	"reflect"
	"testing"
)

func TestHomeIsTheRegisteredBindings(t *testing.T) {
	want := Keymap{
		"space": PlayPause, "j": HoldForward, "k": HoldBack, "h": SentencePrev,
		"l": SentenceNext, "s": Slower, "f": Faster, "q": Quit, "ctrl+c": Quit,
		"g g": Top, "G": Bottom, "t": Tree, "d": Peek, "D": PeekClose,
		"w": HeadingPrev, "e": HeadingNext, "%": Percent,
		"/": Search, "n": SearchNext, "N": SearchPrev,
	}
	if got := Home(); !reflect.DeepEqual(got, want) {
		t.Errorf("Home() = %v, want %v", got, want)
	}
}

func TestNoFeatureClashes(t *testing.T) {
	if c := Clashes(); len(c) > 0 {
		t.Errorf("sequences bound more than once: %v", c)
	}
	names := map[string]bool{}
	for _, f := range Registered() {
		if names[f.Name] {
			t.Errorf("feature %q registered twice", f.Name)
		}
		names[f.Name] = true
	}
}

func TestClashKeepsFirstFeature(t *testing.T) {
	defer Register(Feature{Name: "aaa", Bindings: []Binding{{"q", "mine"}}})()
	if c := Clashes(); !reflect.DeepEqual(c, []string{"q"}) {
		t.Errorf("Clashes() = %v, want [q]", c)
	}
	if got := Home()["q"]; got != "mine" {
		t.Errorf(`Home()["q"] = %q, want the first feature by name`, got)
	}
}
