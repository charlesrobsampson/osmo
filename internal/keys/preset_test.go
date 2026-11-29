package keys

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestPresetsAreListedByName(t *testing.T) {
	if got := Presets(); !reflect.DeepEqual(got, []string{"home", "lefty", "thumb", "vim"}) {
		t.Errorf("Presets() = %v, want [home lefty thumb vim]", got)
	}
}

func TestEveryPresetIsClashFreeAndKeepsEveryAction(t *testing.T) {
	for _, name := range Presets() {
		t.Run(name, func(t *testing.T) {
			km, err := FromConfig(name, nil)
			if err != nil {
				t.Fatalf("FromConfig(%q) = %v", name, err)
			}
			bound := map[Action]bool{}
			for _, a := range km {
				bound[a] = true
			}
			for _, a := range Home() {
				if !bound[a] {
					t.Errorf("preset %s leaves %s without a key", name, a)
				}
			}
		})
	}
}

func TestHomePresetIsTheHomeKeymap(t *testing.T) {
	km, err := FromConfig("home", nil)
	if err != nil || !reflect.DeepEqual(km, Home()) {
		t.Errorf("FromConfig(home) = %v, %v; want Home()", km, err)
	}
}

func TestBlockViewIsBInHomeAndCapitalBInVim(t *testing.T) {
	if got := Home()["b"]; got != BlockView {
		t.Errorf("home b does %q, want %q", got, BlockView)
	}
	km, err := FromConfig("vim", nil)
	if err != nil {
		t.Fatal(err)
	}
	if km["b"] != HeadingPrev || km["B"] != BlockView {
		t.Errorf("vim b does %q and B %q, want heading_prev and block_view", km["b"], km["B"])
	}
}

func TestVimPreset(t *testing.T) {
	km, err := FromConfig("vim", nil)
	if err != nil {
		t.Fatal(err)
	}
	for seq, want := range map[string]Action{
		"g g": Top, "G": Bottom, "j": HoldForward, "k": HoldBack, "w": HeadingNext, "b": HeadingPrev,
		"(": SentencePrev, ")": SentenceNext, "Z Z": Quit, "q": Quit, "/": Search, "B": BlockView,
	} {
		if km[seq] != want {
			t.Errorf("vim[%q] = %q, want %q", seq, km[seq], want)
		}
	}
	if a, ok := km["e"]; ok {
		t.Errorf("vim still binds e to %s", a)
	}
}

func TestFromConfig(t *testing.T) {
	tests := []struct {
		name    string
		preset  string
		bind    map[string][]string
		check   func(Keymap) string
		wantErr []string
	}{
		{name: "rebinds an action", preset: "home", bind: map[string][]string{"play_pause": {"p"}},
			check: func(km Keymap) string {
				if km["p"] != PlayPause || km["space"] != "" {
					return "p should pause and space should be free"
				}
				return ""
			}},
		{name: "two keys for one action", preset: "home", bind: map[string][]string{"play_pause": {"space", "p"}},
			check: func(km Keymap) string {
				if km["p"] != PlayPause || km["space"] != PlayPause {
					return "both keys should pause"
				}
				return ""
			}},
		{name: "empty list unbinds", preset: "vim", bind: map[string][]string{"quit": {}},
			check: func(km Keymap) string {
				if _, ok := km["q"]; ok {
					return "q is still bound"
				}
				return ""
			}},
		{name: "bind wins over the preset", preset: "vim", bind: map[string][]string{"heading_next": {"e"}},
			check: func(km Keymap) string {
				if km["e"] != HeadingNext || km["w"] != "" {
					return "e should go to the next heading and w should be free"
				}
				return ""
			}},
		{name: "spacing in a sequence is normalised", preset: "home", bind: map[string][]string{"top": {"u  u"}},
			check: func(km Keymap) string {
				if km["u u"] != Top {
					return `want "u u"`
				}
				return ""
			}},
		{name: "unknown preset", preset: "emacs", wantErr: []string{`unknown preset "emacs"`, "home, lefty, thumb, vim"}},
		{name: "unknown action", preset: "home", bind: map[string][]string{"frobnicate": {"x"}}, wantErr: []string{`unknown action "frobnicate"`}},
		{name: "capitalised modifier", preset: "home", bind: map[string][]string{"quit": {"Ctrl+Q"}}, wantErr: []string{"quit", `"Ctrl+Q"`, "ctrl+q"}},
		{name: "capital after a modifier", preset: "home", bind: map[string][]string{"quit": {"ctrl+Q"}}, wantErr: []string{`"ctrl+Q"`}},
		{name: "not a key name", preset: "home", bind: map[string][]string{"quit": {"q", "nonsense key"}}, wantErr: []string{`"nonsense"`}},
		{name: "unknown named key", preset: "home", bind: map[string][]string{"quit": {"escape"}}, wantErr: []string{`"escape"`}},
		{name: "named keys and modifiers are fine", preset: "home", bind: map[string][]string{"quit": {"ctrl+alt+x", "f5", "pgdown", "shift+tab", "é", "Z Z"}},
			check: func(km Keymap) string {
				if km["ctrl+alt+x"] != Quit || km["Z Z"] != Quit {
					return "the keys should be bound"
				}
				return ""
			}},
		{name: "empty key", preset: "home", bind: map[string][]string{"top": {" "}}, wantErr: []string{"top", "empty", "space"}},
		{name: "duplicate names both actions", preset: "home", bind: map[string][]string{"play_pause": {"q"}},
			wantErr: []string{`"q" is bound to both`, "play_pause", "quit"}},
		{name: "prefix names both actions", preset: "home", bind: map[string][]string{"search": {"g"}},
			wantErr: []string{`"g" (search) is the start of "g g" (top)`}},
		{name: "all clashes at once", preset: "home", bind: map[string][]string{"play_pause": {"q"}, "search": {"g"}},
			wantErr: []string{`"q" is bound to both`, `"g" (search) is the start`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			km, err := FromConfig(tt.preset, tt.bind)
			if len(tt.wantErr) > 0 {
				if err == nil || km != nil {
					t.Fatalf("FromConfig = %v, %v; want an error", km, err)
				}
				for _, w := range tt.wantErr {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("error %q lacks %q", err, w)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if msg := tt.check(km); msg != "" {
				t.Error(msg)
			}
		})
	}
}

func TestMergeKeepsClashesForListing(t *testing.T) {
	bs, err := Merge("home", map[string][]string{"play_pause": {"q"}})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range bs {
		if b.Seq == "q" {
			n++
		}
	}
	if n != 2 || len(Check(bs)) != 1 {
		t.Errorf("q bound %d times and %d clashes; want 2 and 1", n, len(Check(bs)))
	}
}

func TestRebind(t *testing.T) {
	tests := []struct {
		name    string
		action  Action
		seqs    []string
		wantErr string
		want    func(Keymap) bool
	}{
		{"moves the key", PlayPause, []string{"p"}, "", func(km Keymap) bool { return km["p"] == PlayPause && km["space"] == "" }},
		{"unbinds", Faster, nil, "", func(km Keymap) bool { return km["f"] == "" }},
		{"refuses a taken key", PlayPause, []string{"q"}, `"q" is bound to both`, nil},
		{"refuses a prefix", Search, []string{"g"}, "is the start of", nil},
		{"refuses an unknown action", "frobnicate", []string{"x"}, "unknown action", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := Home()
			got, err := Rebind(before, tt.action, tt.seqs...)
			if !reflect.DeepEqual(before, Home()) {
				t.Fatal("Rebind changed the keymap it was given")
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || got != nil {
					t.Errorf("Rebind = %v, %v; want error with %q", got, err, tt.wantErr)
				}
				return
			}
			if err != nil || !tt.want(got) {
				t.Errorf("Rebind = %v, %v", got, err)
			}
		})
	}
}

func TestRebindRoundTripsThroughTheConfigForm(t *testing.T) {
	actions := Actions()
	rapid.Check(t, func(t *rapid.T) {
		preset := rapid.SampledFrom(Presets()).Draw(t, "preset")
		km, err := FromConfig(preset, nil)
		if err != nil {
			t.Fatal(err)
		}
		for range rapid.IntRange(1, 4).Draw(t, "rebinds") {
			a := rapid.SampledFrom(actions).Draw(t, "action")
			seqs := rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9]( [a-zA-Z0-9])?`), 0, 2).Draw(t, "seqs")
			if next, err := Rebind(km, a, seqs...); err == nil {
				km = next
			}
		}
		got, err := FromConfig(preset, overridesOf(t, preset, km))
		if err != nil || !reflect.DeepEqual(got, km) {
			t.Fatalf("round trip gave %v, %v; want %v", got, err, km)
		}
	})
}

func TestOverridesRefusesABrokenBase(t *testing.T) {
	if o, err := Overrides("nope", Home()); err == nil || o != nil || !strings.Contains(err.Error(), `unknown preset "nope"`) {
		t.Errorf("Overrides(nope) = %v, %v; want an error naming the preset", o, err)
	}
}

func TestEveryDefaultKeyIsOneTheReaderCanProduce(t *testing.T) {
	for _, b := range Bindings(Home()) {
		for _, k := range strings.Fields(b.Seq) {
			if !validKey(k) {
				t.Errorf("%s is bound to %q, which validKey refuses", b.Action, k)
			}
		}
	}
}

func TestOverridesIsEmptyForThePreset(t *testing.T) {
	for _, name := range Presets() {
		km, _ := FromConfig(name, nil)
		if o, err := Overrides(name, km); err != nil || len(o) != 0 {
			t.Errorf("Overrides(%s) = %v, %v; want none", name, o, err)
		}
	}
}

func TestActionsAreSortedAndUnique(t *testing.T) {
	a := Actions()
	if !slices.IsSorted(a) || len(slices.Compact(slices.Clone(a))) != len(a) || !slices.Contains(a, PlayPause) {
		t.Errorf("Actions() = %v", a)
	}
}

func overridesOf(t *rapid.T, preset string, km Keymap) map[string][]string {
	o, err := Overrides(preset, km)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestEveryPresetReachesEveryActionThroughTheMatcher(t *testing.T) {
	for _, name := range Presets() {
		km, err := FromConfig(name, nil)
		if err != nil {
			t.Fatalf("FromConfig(%q) = %v", name, err)
		}
		for _, a := range Actions() {
			reached := false
			for _, b := range Bindings(km) {
				if b.Action != a {
					continue
				}
				keys := strings.Fields(b.Seq)
				m := NewMatcher(km)
				if a == JumpBack || a == JumpForward {
					// The reader presses mark_go's key, then looks the pair up.
					res, got := m.Feed(keys[0])
					reached = reached || (res == Match && got == MarkGo && len(keys) == 2 && km[keys[0]+" "+keys[1]] == a)
					continue
				}
				var res Result
				var got Action
				for _, k := range keys {
					res, got = m.Feed(k)
				}
				reached = reached || (res == Match && got == a)
			}
			if !reached {
				t.Errorf("%s: no key presses reach %s", name, a)
			}
		}
	}
}

func TestLeftyUsesOnlyKeysTheLeftHandReaches(t *testing.T) {
	km, err := FromConfig("lefty", nil)
	if err != nil {
		t.Fatal(err)
	}
	const left = "qwertasdfgzxcvb"
	for seq, a := range km {
		for _, k := range strings.Fields(seq) {
			rest := k
			for _, m := range []string{"ctrl+", "alt+", "shift+"} {
				rest = strings.TrimPrefix(rest, m)
			}
			if !strings.Contains(left, strings.ToLower(rest)) && !slices.Contains([]string{"space", "tab", "esc", "f1"}, rest) {
				t.Errorf("lefty binds %s to %q, which the right hand reaches", a, seq)
			}
		}
	}
}

func TestThumbPlaysWithSpaceAndStepsWithTheArrows(t *testing.T) {
	km, err := FromConfig("thumb", nil)
	if err != nil {
		t.Fatal(err)
	}
	for seq, want := range map[string]Action{
		"space": PlayPause, "left": SentencePrev, "right": SentenceNext, "up": Faster, "down": Slower,
		"b": HoldBack, "n": HoldForward, "B": BlockView, "enter": SearchNext, "N": SearchPrev,
	} {
		if km[seq] != want {
			t.Errorf("thumb[%q] = %q, want %q", seq, km[seq], want)
		}
	}
}

func TestVimAddsMarkAndJumpKeys(t *testing.T) {
	km, err := FromConfig("vim", nil)
	if err != nil {
		t.Fatal(err)
	}
	for seq, want := range map[string]Action{"'": MarkGo, "ctrl+o": JumpBack} {
		if km[seq] != want {
			t.Errorf("vim[%q] = %q, want %q", seq, km[seq], want)
		}
	}
}
