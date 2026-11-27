package config

import (
	"strings"
	"testing"
)

func TestStrip(t *testing.T) {
	tests := []struct {
		name, in, want string
		err            string
	}{
		{"none", `{"a": 1}`, `{"a": 1}`, ""},
		{"line comment", "1 // x\n2", "1     \n2", ""},
		{"line comment at end without newline", "1 // x", "1     ", ""},
		{"block comment", "1 /* x */ 2", "1         2", ""},
		{"block comment keeps lines", "1 /* a\nb */ 2", "1     \n     2", ""},
		{"block does not nest", "/* a /* b */ c */", "             c */", ""},
		{"slashes in a string", `"http://x" // y`, `"http://x"     `, ""},
		{"block opener in a string", `"a /* b" 1`, `"a /* b" 1`, ""},
		{"escaped quote before slashes", `"a\" // b" // c`, `"a\" // b"     `, ""},
		{"escaped backslash then quote", `"a\\" // c`, `"a\\"     `, ""},
		{"lone slash stays", "1 / 2", "1 / 2", ""},
		{"star slash alone stays", "1 */ 2", "1 */ 2", ""},
		{"crlf", "1 // x\r\n2", "1     \r\n2", ""},
		{"bom", "\xEF\xBB\xBF{}", "   {}", ""},
		{"line comment inside block", "/* // */ 1", "         1", ""},
		{"block inside line comment", "// /* \n1 */", "      \n1 */", ""},
		{"unterminated block", "{}\n\n/* x", "", "line 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Strip([]byte(tt.in))
			if tt.err != "" {
				e, ok := err.(*Error)
				if !ok || e.Line != 3 {
					t.Fatalf("err %v, want an Error at %s", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if len(got) != len(tt.in) || strings.Count(string(got), "\n") != strings.Count(tt.in, "\n") {
				t.Errorf("length or lines changed: %q", got)
			}
		})
	}
}
