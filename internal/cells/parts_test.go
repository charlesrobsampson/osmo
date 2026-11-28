package cells

import (
	"slices"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"pgregory.net/rapid"
)

func partTexts(parts []Part) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p.Text)
	}
	return out
}

func TestParts(t *testing.T) {
	tests := []struct {
		name  string
		token string
		limit int
		want  []string
	}{
		{"path", "path/to/file.txt", 14, []string{"path/", "to/", "file.", "txt"}},
		{"fixture path", "cmd/jybe/queue_test.go", 14, []string{"cmd/", "jybe/", "queue_", "test.", "go"}},
		{"url keeps its scheme", "https://example.com/a/b", 14, []string{"https://", "example.", "com/", "a/", "b"}},
		{"snake case", "snake_case_name", 14, []string{"snake_", "case_", "name"}},
		{"two runs", "a-b-c", 14, []string{"a-", "b-", "c"}},
		{"run of separators is one cut", "dir/../up/x", 14, []string{"dir/../", "up/", "x"}},
		{"unbroken word, equal chunks", strings.Repeat("a", 40), 14, []string{strings.Repeat("a", 14), strings.Repeat("a", 14), strings.Repeat("a", 12)}},
		{"unbroken word, even thirds", strings.Repeat("a", 30), 14, []string{strings.Repeat("a", 10), strings.Repeat("a", 10), strings.Repeat("a", 10)}},
		{"one separator over the limit", "abcdefghij/klmnopqrstuvwxyz", 14, []string{"abcdefghij/", "klmnopqr", "stuvwxyz"}},
		{"wide characters are never cut", "你好世界你好世界你好", 14, []string{"你好世界你", "好世界你好"}},
		{"nine wide characters need two parts, not three", "你好世界你好世界你", 14, []string{"你好世界你", "好世界你"}},
		{"just over the limit in wide characters", "你好世界你好世", 12, []string{"你好世界", "你好世"}},
		{"combining mark stays with its letter", strings.Repeat("é", 15), 14, []string{strings.Repeat("é", 8), strings.Repeat("é", 7)}},
		{"and/or", "and/or", 14, []string{"and/or"}},
		{"well-known", "well-known", 14, []string{"well-known"}},
		{"e.g.", "e.g.", 14, []string{"e.g."}},
		{"apostrophe", "it's", 14, []string{"it's"}},
		{"digits are not letters", "3.14", 14, []string{"3.14"}},
		{"thousands", "1,000", 14, []string{"1,000"}},
		{"colon alone is no separator", "key:value:more", 14, []string{"key:value:more"}},
		{"edge punctuation stays in the end parts", "(a/b/c).", 14, []string{"(a/", "b/", "c)."}},
		{"empty", "", 14, []string{""}},
		{"one rune", "x", 14, []string{"x"}},
		{"limit off", "a/b/c/d/e/f/g/h/i/j/k/l/m/n", 0, []string{"a/b/c/d/e/f/g/h/i/j/k/l/m/n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := partTexts(Parts(tt.token, tt.limit)); !slices.Equal(got, tt.want) {
				t.Errorf("Parts(%q, %d) = %q, want %q", tt.token, tt.limit, got, tt.want)
			}
		})
	}
}

func TestPartsOffsetsAreTheTextPositions(t *testing.T) {
	token := "https://example.com/a/b"
	for _, p := range Parts(token, 14) {
		if token[p.Start:p.End] != p.Text {
			t.Errorf("part %q has offsets %d:%d, which are %q", p.Text, p.Start, p.End, token[p.Start:p.End])
		}
	}
}

func tokenGen() *rapid.Generator[string] {
	pieces := []string{"a", "bc", "é", "你", "é", "/", "_", "-", ".", ":", "//", "3", "​", "'"}
	return rapid.Custom(func(t *rapid.T) string {
		return strings.Join(rapid.SliceOfN(rapid.SampledFrom(pieces), 0, 60).Draw(t, "pieces"), "")
	})
}

func TestPropPartsJoinGiveBackTheToken(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		token := tokenGen().Draw(t, "token")
		limit := rapid.IntRange(-1, 30).Draw(t, "limit")
		var b strings.Builder
		for _, p := range Parts(token, limit) {
			b.WriteString(p.Text)
		}
		if b.String() != token {
			t.Fatalf("parts of %q joined give %q", token, b.String())
		}
	})
}

func TestPropPartsAreMonotonicAndContiguous(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		token := tokenGen().Draw(t, "token")
		limit := rapid.IntRange(-1, 30).Draw(t, "limit")
		parts := Parts(token, limit)
		if len(parts) == 0 {
			t.Fatal("no parts")
		}
		at := 0
		for _, p := range parts {
			if p.Start != at || p.End < p.Start || token[p.Start:p.End] != p.Text {
				t.Fatalf("part %+v of %q does not follow position %d", p, token, at)
			}
			if len(parts) > 1 && p.Text == "" {
				t.Fatalf("empty part in %q", partTexts(parts))
			}
			at = p.End
		}
		if at != len(token) {
			t.Fatalf("parts end at %d of %d", at, len(token))
		}
	})
}

func TestPropPartsFitTheLimit(t *testing.T) {
	cond := runewidth.NewCondition()
	cond.EastAsianWidth = false
	rapid.Check(t, func(t *rapid.T) {
		token := tokenGen().Draw(t, "token")
		limit := rapid.IntRange(2, 30).Draw(t, "limit") // two cells hold the widest character
		for _, p := range Parts(token, limit) {
			if w := cond.StringWidth(p.Text); w > limit {
				t.Fatalf("part %q of %q is %d cells, limit %d", p.Text, token, w, limit)
			}
		}
	})
}

func TestPropShortTokenWithoutSeparatorsIsOnePart(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		token := rapid.StringMatching(`[a-zé你]{0,7}`).Draw(t, "token")
		if got := Parts(token, 14); len(got) != 1 {
			t.Fatalf("Parts(%q) = %q", token, partTexts(got))
		}
	})
}

func TestPropWidePartsAreAsFewAsTheLimitAllows(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		token := rapid.StringMatching(`[你好世界]{1,40}`).Draw(t, "token")
		limit := 2 * rapid.IntRange(1, 15).Draw(t, "half")
		total := Width(token)
		if got, want := len(Parts(token, limit)), (total+limit-1)/limit; got != want {
			t.Fatalf("%q at limit %d: %d parts, want %d", token, limit, got, want)
		}
	})
}
