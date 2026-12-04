package block

import (
	"strings"
	"testing"
)

// classes renders a line as text with each class run in brackets: K keyword,
// S string, C comment, N number; plain text is bare.
func classes(l Line) string {
	tag := map[Class]string{Keyword: "K", String: "S", Comment: "C", Number: "N"}
	var sb strings.Builder
	for _, s := range l {
		if t, ok := tag[s.Class]; ok {
			sb.WriteString(t + "[" + s.Text + "]")
		} else {
			sb.WriteString(s.Text)
		}
	}
	return sb.String()
}

func TestHighlight(t *testing.T) {
	tests := []struct {
		name string
		lang string
		raw  string
		want []string
	}{
		{"go", "go", "func main() { x := 42 // go\n\ts := \"a\\\"b\"\n}", []string{
			"K[func] main() { x := N[42] C[// go]", "    s := S[\"a\\\"b\"]", "}"}},
		{"go raw string runs over lines", "go", "s := `a\nb` + c", []string{"s := S[`a]", "S[b`] + c"}},
		{"block comment runs over lines", "c", "int /* a\nb */ x;", []string{"K[int] C[/* a]", "C[b */] x;"}},
		{"python triple quotes", "py", "\"\"\"doc\nmore\"\"\"\nreturn None", []string{"S[\"\"\"doc]", "S[more\"\"\"]", "K[return] K[None]"}},
		{"python comment", "python", "x = 1.5 # note", []string{"x = N[1.5] C[# note]"}},
		{"a number inside a name is not a number", "go", "x1 := y2", []string{"x1 := y2"}},
		{"hash inside a string is no comment", "sh", "echo \"a # b\" # c", []string{"echo S[\"a # b\"] C[# c]"}},
		{"json", "json", "{\"a\": [1, true, null]}", []string{"{S[\"a\"]: [N[1], K[true], K[null]]}"}},
		{"sql ignores case", "sql", "SELECT 1 -- x", []string{"K[SELECT] N[1] C[-- x]"}},
		{"unterminated quote ends with the line", "go", "a := \"x\nb := 1", []string{"a := S[\"x]", "b := N[1]"}},
		{"unknown language is plain", "klingon", "if x := \"a\" // b", []string{"if x := \"a\" // b"}},
		{"no language is plain", "", "if x", []string{"if x"}},
		{"tabs and CRLF", "go", "\treturn 1\r\n\treturn 2\r\n", []string{"    K[return] N[1]", "    K[return] N[2]"}},
		{"empty code", "go", "", []string{""}},
		{"non-ASCII text", "go", "s := \"héllo\" // ünï 日本", []string{"s := S[\"héllo\"] C[// ünï 日本]"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines := Highlight(tc.raw, tc.lang)
			var got []string
			for _, l := range lines {
				got = append(got, classes(l))
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestCode(t *testing.T) {
	long := strings.Repeat("0123456789", 3)
	tests := []struct {
		name string
		raw  string
		view View
		want string
	}{
		{"gutter", "a\nb", View{Width: 20, Height: 5}, "1 | a\n2 | b"},
		{"gutter grows to the last number", strings.Repeat("x\n", 10), View{Width: 20, Height: 12, Unicode: true},
			" 1 │ x\n 2 │ x\n 3 │ x\n 4 │ x\n 5 │ x\n 6 │ x\n 7 │ x\n 8 │ x\n 9 │ x\n10 │ x"},
		{"hundred lines", strings.Repeat("x\n", 100), View{Width: 20, Height: 1, Row: 99}, "100 | x"},
		{"long line cut with the marker", long, View{Width: 14, Height: 3, NoWrap: true}, "1 | 012345678~"},
		{"scrolled sideways", long, View{Width: 14, Height: 3, Col: 8, NoWrap: true}, "1 | ~90123456~"},
		{"scrolled to the end", long, View{Width: 14, Height: 3, Col: 99, NoWrap: true}, "1 | ~123456789"},
		{"scrolled down", "a\nb\nc\nd", View{Width: 10, Height: 2, Row: 2}, "3 | c\n4 | d"},
		{"scrolled past the end", "a\nb\nc\nd", View{Width: 10, Height: 2, Row: 9}, "3 | c\n4 | d"},
		{"wide characters are not split", "日本語日本語日本語", View{Width: 10, Height: 1, NoWrap: true}, "1 | 日本~"},
		{"narrower than the gutter", "a", View{Width: 2, Height: 1}, "1~"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines, _ := Code(Highlight(tc.raw, ""), tc.view)
			if got := render(lines); got != tc.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

func TestCodeMax(t *testing.T) {
	_, got := Code(Highlight(strings.Repeat("x\n", 9)+strings.Repeat("y", 30), ""), View{Width: 14, Height: 4, NoWrap: true})
	if want := (Max{Row: 6, Col: 30 - 9}); got != want {
		t.Errorf("max %+v, want %+v", got, want)
	}
}

func TestCodeWraps(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		view View
		want string
	}{
		{"a line that fits", "short", View{Width: 20, Height: 5}, "1 | short"},
		{"prose breaks at spaces", "// the quick brown fox jumps over", View{Width: 17, Height: 9},
			"1 | // the quick \n  | brown fox \n  | jumps over"},
		{"continuation keeps the indent", "    one two three four", View{Width: 16, Height: 9},
			"1 |     one two \n  |     three \n  |     four"},
		{"a word wider than the room breaks mid-word", "abcdefghijklmnop", View{Width: 11, Height: 9},
			"1 | abcdefg\n  | hijklmn\n  | op"},
		{"a long word after text goes to the next row first", "ab cdefghijkl", View{Width: 11, Height: 9},
			"1 | ab \n  | cdefghi\n  | jkl"},
		{"the indent wider than the room is not repeated", "        abcdefgh", View{Width: 9, Height: 9},
			"1 |      \n  | abcde\n  | fgh"},
		{"wide characters stay whole", "日本語日本語日本語", View{Width: 11, Height: 9},
			"1 | 日本語\n  | 日本語\n  | 日本語"},
		{"a tab is expanded before wrapping", "\tone two three", View{Width: 14, Height: 9},
			"1 |     one \n  |     two \n  |     three"},
		{"trailing spaces that spill past the edge add no row", "    abcdefghij   ", View{Width: 14, Height: 9}, "1 |     abcdef\n  |     ghij  "},
		{"a blank line", "a\n\nb", View{Width: 9, Height: 9}, "1 | a\n2 | \n3 | b"},
		{"a break after a hyphen", "alpha-beta-gamma", View{Width: 12, Height: 9},
			"1 | alpha-\n  | beta-\n  | gamma"},
		{"the gutter keeps its width at line 10", strings.Repeat("x\n", 8) + "word word word\nz", View{Width: 11, Height: 12},
			" 1 | x\n 2 | x\n 3 | x\n 4 | x\n 5 | x\n 6 | x\n 7 | x\n 8 | x\n 9 | word \n   | word \n   | word\n10 | z"},
		{"scrolled by display rows", "aaa bbb ccc ddd", View{Width: 9, Height: 2, Row: 1},
			"  | bbb \n  | ccc "},
		{"scrolled past the end", "aaa bbb ccc ddd", View{Width: 9, Height: 2, Row: 99},
			"  | ccc \n  | ddd"},
		{"narrower than the gutter", "abc", View{Width: 2, Height: 3}, "1~"},
		{"one cell", "abc", View{Width: 1, Height: 3}, "~"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines, _ := Code(Highlight(tc.raw, ""), tc.view)
			if got := render(lines); got != tc.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

func TestCodeWrapMax(t *testing.T) {
	_, got := Code(Highlight("aaa bbb ccc ddd\nx", ""), View{Width: 9, Height: 2})
	if want := (Max{Row: 3}); got != want {
		t.Errorf("max %+v, want %+v", got, want)
	}
}

func TestCodeWrapKeepsColors(t *testing.T) {
	lines, _ := Code(Highlight("return \"abc def\" // note", "go"), View{Width: 14, Height: 5})
	var got []string
	for _, l := range lines {
		got = append(got, classes(l[1:]))
	}
	if want := "K[return]  | S[\"abc def\"]  | C[// note]"; strings.Join(got, " | ") != want {
		t.Errorf("got %q", strings.Join(got, " | "))
	}
}

func TestCodeKeepsColors(t *testing.T) {
	lines, _ := Code(Highlight("return 1", "go"), View{Width: 20, Height: 1})
	if got := classes(lines[0][1:]); got != "K[return] N[1]" {
		t.Errorf("got %q", got)
	}
}

func BenchmarkHighlight(b *testing.B) {
	raw := strings.Repeat("func f(x int) string { return \"a\" + `b` /* c */ } // d\n", 10000)
	b.SetBytes(int64(len(raw)))
	for i := 0; i < b.N; i++ {
		Highlight(raw, "go")
	}
}
