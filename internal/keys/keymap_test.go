package keys

import "testing"

func TestHomeHasCoreKeys(t *testing.T) {
	want := map[string]Action{
		"space": PlayPause, "j": HoldForward, "k": HoldBack,
		"h": SentencePrev, "l": SentenceNext, "s": Slower, "f": Faster,
		"q": Quit, "g g": Top, "G": Bottom,
	}
	km := Home()
	for seq, a := range want {
		got, ok := km[seq]
		if !ok || got != a {
			t.Errorf("home[%q] = %q, %v; want %q", seq, got, ok, a)
		}
	}
}

func TestHomeKeysFor(t *testing.T) {
	km := Home()
	if k, ok := km.KeyFor(HoldForward); !ok || k != 'j' {
		t.Errorf("HoldForward key = %q, %v", k, ok)
	}
	if k, ok := km.KeyFor(HoldBack); !ok || k != 'k' {
		t.Errorf("HoldBack key = %q, %v", k, ok)
	}
	if _, ok := (Keymap{}).KeyFor(HoldBack); ok {
		t.Error("empty keymap has a hold key")
	}
}

func TestMatcherSequences(t *testing.T) {
	m := NewMatcher(Home())
	step := func(key string, wantRes Result, wantAct Action) {
		t.Helper()
		res, act := m.Feed(key)
		if res != wantRes || act != wantAct {
			t.Fatalf("Feed(%q) = %v, %q; want %v, %q", key, res, act, wantRes, wantAct)
		}
	}
	step("g", Pending, "")
	step("g", Match, Top)
	step("g", Pending, "")
	step("x", NoMatch, "")   // g then x: reset, x is unbound
	step("G", Match, Bottom) // nothing left pending
	step("g", Pending, "")
	step("q", Match, Quit) // the broken prefix is dropped, q is retried alone
	step("z", NoMatch, "")
}

func TestMatcherReset(t *testing.T) {
	m := NewMatcher(Home())
	m.Feed("g")
	m.Reset()
	if res, _ := m.Feed("g"); res != Pending {
		t.Errorf("after Reset, g = %v, want Pending", res)
	}
}

func TestMatcherFromData(t *testing.T) {
	m := NewMatcher(Keymap{"a": Faster, "a b": Slower})
	if res, act := m.Feed("a"); res != Match || act != Faster {
		// a is complete even though "ab" exists: the shorter binding wins
		t.Errorf("Feed(a) = %v, %q", res, act)
	}
}

func TestMatcherNamedKeysAreNotPrefixes(t *testing.T) {
	m := NewMatcher(Home())
	for _, k := range []string{"c", "x", "z", "p", "v"} {
		if res, _ := m.Feed(k); res != NoMatch {
			t.Errorf("Feed(%q) = %v, want NoMatch", k, res)
		}
	}
	if res, act := m.Feed("ctrl+c"); res != Match || act != Quit {
		t.Errorf("ctrl+c = %v, %q", res, act)
	}
}

func TestHomeHasSectionKeys(t *testing.T) {
	km := Home()
	for key, want := range map[string]Action{"w": HeadingPrev, "e": HeadingNext, "%": Percent} {
		if got := km[key]; got != want {
			t.Errorf("home[%q] = %q, want %q", key, got, want)
		}
	}
}

func TestHomeHasPeekKeys(t *testing.T) {
	km := Home()
	for key, want := range map[string]Action{"d": Peek, "D": PeekClose} {
		if got := km[key]; got != want {
			t.Errorf("home[%q] = %q, want %q", key, got, want)
		}
	}
}

func TestHomeHasSearchKeys(t *testing.T) {
	km := Home()
	for key, want := range map[string]Action{"/": Search, "n": SearchNext, "N": SearchPrev} {
		if got := km[key]; got != want {
			t.Errorf("home[%q] = %q, want %q", key, got, want)
		}
	}
}

func TestMatcherCount(t *testing.T) {
	tests := []struct {
		name      string
		keys      []string
		wantAct   Action
		wantCount int
	}{
		{"no count", []string{"%"}, Percent, 0},
		{"one digit", []string{"5", "%"}, Percent, 5},
		{"two digits", []string{"5", "0", "%"}, Percent, 50},
		{"zero is not a start", []string{"0", "5", "%"}, Percent, 5},
		{"dropped by an unbound key", []string{"5", "x", "%"}, Percent, 0},
		{"dropped by a bound key", []string{"5", "q", "%"}, Percent, 0},
		{"kept through a sequence", []string{"3", "g", "g"}, Top, 3},
		{"huge counts are capped", []string{"9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "9", "%"}, Percent, maxCount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewMatcher(Home())
			var res Result
			var act Action
			for _, k := range tt.keys {
				res, act = m.Feed(k)
			}
			if res != Match || act != tt.wantAct || m.Count() != tt.wantCount {
				t.Errorf("= %v, %q, count %d; want Match, %q, count %d", res, act, m.Count(), tt.wantAct, tt.wantCount)
			}
		})
	}
}

func TestMatcherEmptyKey(t *testing.T) {
	if res, _ := NewMatcher(Home()).Feed(""); res != NoMatch {
		t.Errorf("Feed(\"\") = %v, want NoMatch", res)
	}
}

func TestMatcherCountIsUsedOnce(t *testing.T) {
	m := NewMatcher(Home())
	m.Feed("4")
	m.Feed("%")
	m.Feed("%")
	if m.Count() != 0 {
		t.Errorf("second %% reused the count: %d", m.Count())
	}
}

func TestMatcherBoundDigitIsNotACount(t *testing.T) {
	m := NewMatcher(Keymap{"1": Faster, "%": Percent})
	if res, act := m.Feed("1"); res != Match || act != Faster {
		t.Errorf("Feed(1) = %v, %q", res, act)
	}
}

func TestMatcherTyped(t *testing.T) {
	tests := []struct {
		name string
		keys []string
		want int
	}{
		{"nothing typed", nil, 0},
		{"digits wait for a key", []string{"1", "2"}, 12},
		{"a lone zero is not a count", []string{"0"}, 0},
		{"a matched key uses them", []string{"1", "2", "w"}, 0},
		{"an unbound key drops them", []string{"1", "2", "x"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewMatcher(Home())
			for _, k := range tt.keys {
				m.Feed(k)
			}
			if got := m.Typed(); got != tt.want {
				t.Errorf("Typed() = %d, want %d", got, tt.want)
			}
		})
	}
}
