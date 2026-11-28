package doc_test

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/doc"
)

func checkTree(t *rapid.T, d *doc.Document) {
	for i, h := range d.Headings() {
		if h.Level < 1 || h.Level > 6 {
			t.Fatalf("heading %d has level %d", i, h.Level)
		}
		if h.Parent >= i {
			t.Fatalf("heading %d has parent %d, not earlier", i, h.Parent)
		}
		if h.Parent >= 0 {
			if p, _ := d.Heading(h.Parent); p.Level >= h.Level {
				t.Fatalf("heading %d (level %d) has parent %d at level %d", i, h.Level, h.Parent, p.Level)
			}
		}
	}
}

func TestParseJSONNeverPanicsOnAnyBytes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rapid.OneOf(rapid.String(), rapid.StringMatching(`[\[\]{}:,"/*\\ \n a-z0-9]{0,60}`)).Draw(t, "in")
		if d, err := doc.ParseJSON(strings.NewReader(in)); err == nil {
			checkTree(t, d)
		}
	})
}

// gap marks where comments may go between tokens.
const gap = "\x00"

// value draws a JSON value as text with a gap mark between every two tokens.
func value(t *rapid.T, depth int) string {
	kinds := []string{"str", "num", "null", "obj", "arr"}
	if depth > 9 {
		kinds = kinds[:3]
	}
	switch rapid.SampledFrom(kinds).Draw(t, "kind") {
	case "str":
		return `"` + rapid.StringMatching(`[a-z /]{0,8}`).Draw(t, "s") + `"`
	case "num":
		return rapid.SampledFrom([]string{"0", "-3", "1.5", "2e9"}).Draw(t, "n")
	case "null":
		return "null"
	case "obj":
		var parts []string
		for range rapid.IntRange(0, 4).Draw(t, "members") {
			key := rapid.SampledFrom([]string{"a", "b", "name", "id", "title", "c d"}).Draw(t, "key")
			parts = append(parts, gap+`"`+key+`"`+gap+":"+gap+value(t, depth+1)+gap)
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	var parts []string
	for range rapid.IntRange(0, 4).Draw(t, "items") {
		parts = append(parts, gap+value(t, depth+1)+gap)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func TestParseJSONCommentsDoNotChangeTheTree(t *testing.T) {
	comments := []string{" ", "\n", " /* c */ ", "// c\n", "/* two\nlines */", " /* // */ "}
	rapid.Check(t, func(t *rapid.T) {
		text := value(t, 0)
		plain, err := doc.ParseJSON(strings.NewReader(strings.ReplaceAll(text, gap, " ")))
		if err != nil {
			t.Fatal(err)
		}
		var sb strings.Builder
		for i, part := range strings.Split(text, gap) {
			if i > 0 {
				sb.WriteString(rapid.SampledFrom(comments).Draw(t, "comment"))
			}
			sb.WriteString(part)
		}
		commented, err := doc.ParseJSON(strings.NewReader(sb.String()))
		if err != nil {
			t.Fatalf("%v in %q", err, sb.String())
		}
		checkTree(t, commented)
		if plain.HeadingCount() != commented.HeadingCount() {
			t.Fatalf("headings %d with comments blanked, %d with them", plain.HeadingCount(), commented.HeadingCount())
		}
		for i, h := range plain.Headings() {
			c, _ := commented.Heading(i)
			if h.Level != c.Level || h.Title != c.Title || h.Parent != c.Parent {
				t.Fatalf("heading %d: %+v, with comments %+v", i, h, c)
			}
		}
	})
}
