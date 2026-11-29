package keys

import "testing"

func TestFoldAndSectionJumpKeysClashWithNothingInAnyPreset(t *testing.T) {
	want := map[string]Action{
		"z a": FoldToggle, "z c": FoldClose, "z o": FoldOpen, "z R": FoldOpenAll, "z M": FoldCloseAll,
		"g u": HeadingParent, "}": HeadingSiblingNext, "{": HeadingSiblingPrev,
		"g }": HeadingGroupNext, "g {": HeadingGroupPrev,
	}
	// lefty has no right-hand keys, so it moves these actions to its own.
	leftyWant := map[string]Action{
		"z a": FoldToggle, "z c": FoldClose, "z e": FoldOpen, "z R": FoldOpenAll, "z V": FoldCloseAll,
		"g w": HeadingParent, "g d": HeadingSiblingNext, "g a": HeadingSiblingPrev,
		"g f": HeadingGroupNext, "g s": HeadingGroupPrev,
	}
	if c := Clashes(); len(c) != 0 {
		t.Errorf("clashes in home: %v", c)
	}
	for _, preset := range Presets() {
		bs, err := Merge(preset, nil)
		if err != nil {
			t.Fatal(err)
		}
		if clashes := Check(bs); len(clashes) != 0 {
			t.Errorf("preset %s: %v", preset, clashes)
		}
		km := Keymap{}
		for _, b := range bs {
			km[b.Seq] = b.Action
		}
		expected := want
		if preset == "lefty" {
			expected = leftyWant
		}
		for seq, action := range expected {
			if km[seq] != action {
				t.Errorf("preset %s: %q does %q, want %q", preset, seq, km[seq], action)
			}
		}
	}
	for _, a := range []Action{"]", "["} {
		if got := Home()[string(a)]; got != DecisionNext && got != DecisionPrev {
			t.Errorf("%s is no longer a decision key: %q", a, got)
		}
	}
}

func TestFoldKeysCanBeRebound(t *testing.T) {
	bs, err := Merge("home", map[string][]string{"fold_toggle": {"Z"}, "heading_parent": {}})
	if err != nil {
		t.Fatal(err)
	}
	km := Keymap{}
	for _, b := range bs {
		km[b.Seq] = b.Action
	}
	if km["Z"] != FoldToggle || km["z a"] != "" || km["g u"] != "" {
		t.Errorf("rebinding not applied: Z=%q za=%q gu=%q", km["Z"], km["z a"], km["g u"])
	}
}
