package keys

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		name string
		in   []Binding
		want []string
	}{
		{"no clash", []Binding{{"g g", Top}, {"G", Bottom}, {"q", Quit}}, nil},
		{"prefix", []Binding{{"g", "jump_here"}, {"g g", Top}},
			[]string{`"g" (jump_here) is the start of "g g" (top), so "g g" can never be reached`}},
		{"prefix three deep", []Binding{{"a", "one"}, {"a b c", "three"}},
			[]string{`"a" (one) is the start of "a b c" (three), so "a b c" can never be reached`}},
		{"same start is fine", []Binding{{"y w", CopyWord}, {"y y", CopySentence}}, nil},
		{"chord a feature reads itself", []Binding{{",", MarkGo}, {", ,", JumpBack}, {", .", JumpForward}}, nil},
		{"chord bound away from the mark key is hidden", []Binding{{"g", Top}, {"g x", JumpBack}},
			[]string{`"g" (top) is the start of "g x" (jump_back), so "g x" can never be reached`}},
		{"other action after the same key", []Binding{{",", MarkGo}, {", x", Top}},
			[]string{`"," (mark_go) is the start of ", x" (top), so ", x" can never be reached`}},
		{"duplicate", []Binding{{"x", Quit}, {"x", Faster}},
			[]string{`"x" is bound to both quit and faster`}},
		{"listed twice", []Binding{{"x", Quit}, {"x", Quit}},
			[]string{`"x" is listed twice for quit`}},
		{"every problem", []Binding{{"x", Quit}, {"x", Faster}, {"g", "a"}, {"g g", "b"}},
			[]string{`"g" (a) is the start of "g g" (b), so "g g" can never be reached`, `"x" is bound to both quit and faster`}},
		{"a digit is reserved for counts", []Binding{{"5", Faster}},
			[]string{`"5" (faster) is reserved: digits typed before a key are a count`}},
		{"zero is not reserved", []Binding{{"0", Top}}, nil},
		{"a digit inside a chord is fine", []Binding{{",", MarkGo}, {", 5", Top}}, []string{`"," (mark_go) is the start of ", 5" (top), so ", 5" can never be reached`}},
		{"a key that is not a prefix of another by letters", []Binding{{"g", "a"}, {"gg", "b"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, c := range Check(tt.in) {
				got = append(got, c.String())
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("Check(%v) =\n%s\nwant\n%s", tt.in, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestCheckAgreesWithTheMatcher(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		seq := rapid.StringMatching(`[ab]( [ab]){0,2}`)
		seqs := rapid.SliceOfNDistinct(seq, 0, 6, func(s string) string { return s })
		var bs []Binding
		km := Keymap{}
		for i, s := range seqs.Draw(t, "seqs") {
			a := Action(string(rune('A' + i)))
			bs = append(bs, Binding{s, a})
			km[s] = a
		}
		duplicated := len(bs) > 0 && rapid.Bool().Draw(t, "duplicated")
		if duplicated {
			bs = append(bs, Binding{bs[0].Seq, "other"})
		}
		reachable := true
		for _, b := range Bindings(km) {
			m := NewMatcher(km)
			var res Result
			var act Action
			for _, k := range strings.Fields(b.Seq) {
				res, act = m.Feed(k)
			}
			reachable = reachable && res == Match && act == b.Action
		}
		clean := len(Check(bs)) == 0
		if (duplicated && clean) || (!duplicated && clean != reachable) {
			t.Fatalf("Check clean = %v, matcher reaches every binding = %v for %v", clean, reachable, bs)
		}
	})
}
