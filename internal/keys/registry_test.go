package keys

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestHomeIsExactlyTheRegisteredBindings(t *testing.T) {
	want := Keymap{}
	for _, f := range Registered() {
		for _, b := range f.Bindings {
			want[b.Seq] = b.Action
		}
	}
	if got := Home(); !reflect.DeepEqual(got, want) {
		t.Errorf("Home() = %v, want the registered bindings %v", got, want)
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

// TestREADMEListsEveryBinding only checks presence: a key in any README key
// table counts, whichever section it is under.
func TestREADMEListsEveryBinding(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cell, _, _ := strings.Cut(strings.TrimPrefix(line, "| "), " |")
		for _, k := range strings.Split(cell, ", ") {
			documented[strings.TrimPrefix(k, "{n}")] = true
		}
	}
	for _, f := range Registered() {
		for _, b := range f.Bindings {
			if seq := strings.ReplaceAll(b.Seq, " ", ""); !documented[seq] {
				t.Errorf("feature %q binds %q, which no README key table lists", f.Name, seq)
			}
		}
	}
}

func TestModeKey(t *testing.T) {
	if got := Home()["r"]; got != Mode {
		t.Errorf("r does %q, want %q", got, Mode)
	}
}

func TestHelpAndToggleKeysClashWithNothing(t *testing.T) {
	km := Home()
	for _, seq := range Clashes() {
		t.Errorf("%q is bound twice", seq)
	}
	if km["?"] != Help || km["K"] != ToggleKeys {
		t.Errorf("? is %q and K is %q, want help and toggle_keys", km["?"], km["K"])
	}
	remove := Register(Feature{Name: "zz", Bindings: []Binding{{"K", Quit}}})
	defer remove()
	if got := Clashes(); len(got) != 1 || got[0] != "K" {
		t.Errorf("clashes = %v, want [K]", got)
	}
}

func TestModeBackKey(t *testing.T) {
	if got := Home()["R"]; got != ModeBack {
		t.Errorf("R does %q, want %q", got, ModeBack)
	}
}
