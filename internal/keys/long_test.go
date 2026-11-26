package keys

import "testing"

func TestLongKeysAreBoundAndClashWithNothing(t *testing.T) {
	home := Home()
	for seq, want := range map[string]Action{"L": LongCycle, "<": WindowLeft, ">": WindowRight} {
		if home[seq] != want {
			t.Errorf("%s does %q, want %q", seq, home[seq], want)
		}
	}
	if c := Clashes(); len(c) != 0 {
		t.Errorf("clashing sequences: %v", c)
	}
}
