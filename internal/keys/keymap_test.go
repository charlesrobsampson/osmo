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
	for _, k := range []string{"c", "x", "r", "p", "a"} {
		if res, _ := m.Feed(k); res != NoMatch {
			t.Errorf("Feed(%q) = %v, want NoMatch", k, res)
		}
	}
	if res, act := m.Feed("ctrl+c"); res != Match || act != Quit {
		t.Errorf("ctrl+c = %v, %q", res, act)
	}
}
