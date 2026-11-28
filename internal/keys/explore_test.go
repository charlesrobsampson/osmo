package keys

import "testing"

func TestExploreIsBoundToEAndClashesWithNothingInAnyPreset(t *testing.T) {
	for _, name := range Presets() {
		km, err := FromConfig(name, nil)
		if err != nil {
			t.Fatalf("preset %s: %v", name, err)
		}
		if km["E"] != Explore {
			t.Errorf("preset %s: E does %q, want %q", name, km["E"], Explore)
		}
	}
	if c := Clashes(); len(c) != 0 {
		t.Errorf("clashing sequences: %v", c)
	}
}

func TestExploreCanBeRebound(t *testing.T) {
	km, err := Rebind(Home(), Explore, "ctrl+e")
	if err != nil {
		t.Fatal(err)
	}
	if km["ctrl+e"] != Explore || km["E"] != "" {
		t.Errorf("after rebinding, ctrl+e = %q and E = %q", km["ctrl+e"], km["E"])
	}
}
