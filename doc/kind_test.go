package doc

import (
	"bytes"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	cut := strings.Repeat("a", SniffBytes-1) + "é"
	tests := []struct {
		name string
		file string
		size int64
		head string
		want Kind
	}{
		{"markdown", "a.md", 20, "# Title\n\nwords here\n", Supported},
		{"markdown long ext", "a.markdown", 20, "words", Supported},
		{"upper case ext", "A.MD", 5, "words", Supported},
		{"plain text", "a.txt", 11, "some words\n", Text},
		{"no extension", "notes", 5, "words", Text},
		{"json is text", "a.json", 8, `{"a": 1}`, Text},
		{"NUL byte", "data", 4, "ab\x00c", Other},
		{"invalid utf-8", "data", 3, "\xff\xfe\xfd", Other},
		{"binary named md", "a.md", 4, "ab\x00c", Other},
		{"empty", "a.txt", 0, "", Empty},
		{"empty markdown", "a.md", 0, "", Empty},
		{"pdf by name", "a.pdf", 5, "words", Other},
		{"png by name", "a.PNG", 5, "words", Other},
		{"too large", "a.txt", MaxSize + 1, "words", TooLarge},
		{"largest allowed", "a.txt", MaxSize, "words", Text},
		{"character cut at the sample edge", "a.txt", SniffBytes + 100, cut[:SniffBytes], Text},
		{"short file ending in half a character", "a.txt", 2, "a\xc3", Other},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Detect(tt.file, tt.size, []byte(tt.head)); got != tt.want {
				t.Errorf("Detect(%q) = %v, want %v", tt.file, got, tt.want)
			}
		})
	}
}

func TestDetectLeavesTheSampleAlone(t *testing.T) {
	head := bytes.Repeat([]byte("é"), 10)
	Detect("a.txt", 100, head)
	if !bytes.Equal(head, bytes.Repeat([]byte("é"), 10)) {
		t.Error("Detect changed its input")
	}
}
