package doc_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc"
)

// outline shows a document as a reader would meet it: each heading as its level
// in #, its title and its parent, and each other paragraph indented under it.
func outline(d *doc.Document) string {
	headings := map[int]int{}
	for i, h := range d.Headings() {
		headings[h.Pos] = i
	}
	var lines []string
	for _, span := range d.Paragraphs() {
		if i, ok := headings[span.Start]; ok {
			h, _ := d.Heading(i)
			lines = append(lines, fmt.Sprintf("%s %s (%d)", strings.Repeat("#", h.Level), h.Title, h.Parent))
			continue
		}
		var words []string
		for p := span.Start; p < span.End; p++ {
			words = append(words, d.WordText(p))
		}
		lines = append(lines, "  "+strings.Join(words, " "))
	}
	return strings.Join(lines, "\n")
}

func lines(s ...string) string { return strings.Join(s, "\n") }

func TestParseJSONTree(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"nested objects keep key order",
			`{"zeta":{"b":1,"a":2},"alpha":{"c":{"d":3}}}`,
			lines("# zeta (-1)", "## b (0)", "  b: 1", "## a (0)", "  a: 2",
				"# alpha (-1)", "## c (3)", "### d (4)", "  d: 3")},
		{"scalars, null and empty containers",
			`{"name":"osmo","n":-1.5e3,"ok":true,"gone":null,"o":{},"l":[]}`,
			lines("# name (-1)", "  name: osmo", "# n (-1)", "  n: -1.5e3", "# ok (-1)", "  ok: true",
				"# gone (-1)", "  gone: null", "# o (-1)", "  o: empty object", "# l (-1)", "  l: empty array")},
		{"array of scalars is one list",
			`{"tags":["a b",2,null,false]}`,
			lines("# tags (-1)", "  a b", "  2", "  null", "  false")},
		{"array items are headings, titled by name, id or title",
			`{"users":[{"id":"u1","name":"ann"},{"title":"boss","id":"x"},{"id":7},{"id":"u9"},"plain"]}`,
			lines("# users (-1)",
				"## [0] ann (0)", "### id (1)", "  id: u1", "### name (1)", "  name: ann",
				"## [1] x (0)", "### title (4)", "  title: boss", "### id (4)", "  id: x",
				"## [2] (0)", "### id (7)", "  id: 7",
				"## [3] u9 (0)", "### id (9)", "  id: u9",
				"## [4] (0)", "  plain")},
		{"escapes and unicode",
			`{"s":"a\"b\nc é","héllo":"你好"}`,
			lines("# s (-1)", `  s: a"b c é`, "# héllo (-1)", "  héllo: 你好")},
		{"keys past level 6 continue as path titles",
			`{"a":{"b":{"c":{"d":{"e":{"f":{"g":{"h":1}}}}}}}}`,
			lines("# a (-1)", "## b (0)", "### c (1)", "#### d (2)", "##### e (3)", "###### f (4)",
				"###### f › g (4)", "###### f › g › h (4)", "  h: 1")},
		{"array items count toward depth",
			`{"a":{"b":{"c":{"d":{"e":[{"name":"x"}]}}}}}`,
			lines("# a (-1)", "## b (0)", "### c (1)", "#### d (2)", "##### e (3)",
				"###### [0] x (4)", "###### [0] x › name (4)", "  name: x")},
		{"mixed array has an item heading for each item",
			`[1,{"a":2}]`,
			lines("# [0] (-1)", "  1", "# [1] (-1)", "## a (1)", "  a: 2")},
		{"root scalar", `"just words"`, "  just words"},
		{"root list", `[1,2]`, lines("  1", "  2")},
		{"root empty object", `{}`, "  empty object"},
		{"empty key", `{"":1}`, lines(`# "" (-1)`, "  : 1")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := doc.ParseJSON(strings.NewReader(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if got := outline(d); got != tt.want {
				t.Errorf("outline:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestParseJSONLongString(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 5000))
	d, err := doc.ParseJSON(strings.NewReader(`{"t":"` + long + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if d.HeadingCount() != 1 || d.ParagraphCount() != 2 || d.WordCount() != 5002 {
		t.Errorf("headings %d paragraphs %d words %d", d.HeadingCount(), d.ParagraphCount(), d.WordCount())
	}
}

func TestParseJSONComments(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"top of the file is the intro",
			"// top\n/* intro\n two */\n{\"a\":1}",
			lines("  top", "  intro two", "# a (-1)", "  a: 1")},
		{"above a key starts its text",
			"{\n  // about a\n  \"a\": 1\n}",
			lines("# a (-1)", "  about a", "  a: 1")},
		{"end of line comes after the value",
			"{\"a\": 1, // after a\n \"b\": 2}",
			lines("# a (-1)", "  a: 1", "  after a", "# b (-1)", "  b: 2")},
		{"after the last member without a comma",
			"{\"a\": 1 // after a\n}",
			lines("# a (-1)", "  a: 1", "  after a")},
		{"above an array item",
			"{\"l\":[\n // first\n {\"name\":\"x\"}\n]}",
			lines("# l (-1)", "## [0] x (0)", "  first", "### name (1)", "  name: x")},
		{"end of line after an object closes",
			"{\"l\":[{\"name\":\"x\"}, // done\n {\"name\":\"y\"}]}",
			lines("# l (-1)", "## [0] x (0)", "  done", "### name (1)", "  name: x",
				"## [1] y (0)", "### name (3)", "  name: y")},
		{"end of line after an opening brace",
			"{\"a\": { // about a\n \"x\":1}}",
			lines("# a (-1)", "  about a", "## x (0)", "  x: 1")},
		{"end of an object stays with the parent",
			"{\"a\":{\"x\":1\n // end of a\n}}",
			lines("# a (-1)", "  end of a", "## x (0)", "  x: 1")},
		{"between a key and its value",
			"{\"a\": /* why\n so */ 1}",
			lines("# a (-1)", "  why so", "  a: 1")},
		{"in a list the comments stay in place",
			"{\"l\":[1, // one\n // two\n 2]}",
			lines("# l (-1)", "  1", "  one", "  two", "  2")},
		{"inside the root object before its first key",
			"{ // config\n \"a\":1}",
			lines("  config", "# a (-1)", "  a: 1")},
		{"after the root value",
			"{\"a\":1}\n// the end",
			lines("# a (-1)", "  a: 1", "  the end")},
		{"slashes inside a string are not a comment",
			`{"url":"http://x.y/z // not","c":"/* nor */"}`,
			lines("# url (-1)", "  url: http://x.y/z // not", "# c (-1)", "  c: /* nor */")},
		{"trailing commas",
			`{"a":[1,2,],"b":{"c":1,},}`,
			lines("# a (-1)", "  1", "  2", "# b (-1)", "## c (1)", "  c: 1")},
		{"byte order mark", "\xef\xbb\xbf{\"a\":1}", lines("# a (-1)", "  a: 1")},
		{"comment after a trailing comma", "{\"a\":1, // x\n}", lines("# a (-1)", "  a: 1", "  x")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := doc.ParseJSON(strings.NewReader(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if got := outline(d); got != tt.want {
				t.Errorf("outline:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestParseJSONErrors(t *testing.T) {
	tests := []struct {
		name, in string
		line     int
	}{
		{"one line", `{"a": 1,, }`, 1},
		{"third line", "{\n\"a\": 1,\n\"b\" 2\n}", 3},
		{"line count ignores comments", "{ // one\n/* two\nthree */\n\"a\" 1}", 4},
		{"two values", "{}\n{}", 2},
		{"unterminated comment", "{}\n/* open", 2},
		{"cut off", `{"a":`, 1},
		{"nothing", "  \n", 1},
		{"too deep", strings.Repeat("[", 100000), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := doc.ParseJSON(strings.NewReader(tt.in))
			var je *doc.JSONError
			if !errors.As(err, &je) || je.Line != tt.line {
				t.Errorf("err = %v, want a JSONError at line %d", err, tt.line)
			}
		})
	}
}

func TestReadJSON(t *testing.T) {
	d, err := doc.Read(strings.NewReader("{\n\"a\": 1,\n\"b\" 2\n}"), "x.json", doc.FormatOf("x.json"))
	if err != nil {
		t.Fatal(err)
	}
	if d.HeadingCount() != 0 || d.WordCount() != 6 {
		t.Errorf("fallback should read as text: %d headings, %d words", d.HeadingCount(), d.WordCount())
	}
	if want := "not valid JSON, reading as text (line 3)"; d.Note() != want {
		t.Errorf("Note() = %q, want %q", d.Note(), want)
	}

	d, err = doc.Read(strings.NewReader(`{"a":1}`), "x.jsonc", doc.FormatOf("x.jsonc"))
	if err != nil || d.HeadingCount() != 1 || d.Note() != "" {
		t.Errorf("valid .jsonc: %d headings, note %q, err %v", d.HeadingCount(), d.Note(), err)
	}
}

func TestLoadJSONByContent(t *testing.T) {
	tests := []struct {
		name, file, body string
		headings         int
		note             string
	}{
		{"json extension", "a.json", `{"a":1}`, 1, ""},
		{"no extension, valid", "config", " \n[{\"a\":1}]", 2, ""},
		{"no extension, invalid stays quiet text", "config", `{"a":`, 0, ""},
		{"no extension, plain words", "notes", "some words", 0, ""},
		{"json lines without an extension", "log", "{\"a\":1}\n{\"b\":2}\n", 0, ""},
		{"jsonl extension stays text", "a.jsonl", `{"a":1}`, 0, ""},
		{"no extension, json over the sample size stays text, as Detect says", "big", `{"a":"` + strings.Repeat("x", doc.SniffBytes) + `"}`, 0, ""},
		{"txt holding json stays text", "a.txt", `{"a":1}`, 0, ""},
		{"invalid json extension says so", "a.json", `{"a":`, 0, "not valid JSON, reading as text (line 1)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.file)
			if err := os.WriteFile(path, []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}
			d, err := doc.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if d.HeadingCount() != tt.headings || d.Note() != tt.note {
				t.Errorf("%d headings, note %q; want %d, %q", d.HeadingCount(), d.Note(), tt.headings, tt.note)
			}
		})
	}
}
