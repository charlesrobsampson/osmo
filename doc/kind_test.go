package doc

import (
	"bytes"
	"strings"
	"testing"
)

const epubHead = "PK\x03\x04\x14\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x08\x00\x00\x00mimetypeapplication/epub+zip"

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
		{"json by extension", "a.json", 8, `{"a": 1}`, JSON},
		{"jsonc by extension", "A.JSONC", 8, `{"a": 1}`, JSON},
		{"invalid json by extension is still json", "a.json", 5, `{"a":`, JSON},
		{"json too big to sniff, by extension", "a.json", SniffBytes + 100, `{"a": 1,`, JSON},
		{"json lines by extension", "a.jsonl", 16, "{\"a\":1}\n{\"b\":2}\n", Text},
		{"json in a txt file", "a.txt", 8, `{"a": 1}`, Text},
		{"no extension, object", "config", 8, `{"a": 1}`, JSON},
		{"no extension, array after blanks", "config", 9, " \n[1, 2]\n", JSON},
		{"no extension, comments and trailing comma", "config", 17, "{\"a\": 1, // one\n}", JSON},
		{"no extension, invalid", "config", 5, `{"a":`, Text},
		{"no extension, json lines", "log", 16, "{\"a\":1}\n{\"b\":2}\n", Text},
		{"no extension, starts with a bracket in prose", "notes", 12, "[1] a note.\n", Text},
		{"no extension, too big to sniff", "config", SniffBytes + 100, `{"a": 1,`, Text},
		{"empty json", "a.json", 0, "", Empty},
		{"NUL byte", "data", 4, "ab\x00c", Other},
		{"invalid utf-8", "data", 3, "\xff\xfe\xfd", Other},
		{"binary named md", "a.md", 4, "ab\x00c", Other},
		{"empty", "a.txt", 0, "", Empty},
		{"empty markdown", "a.md", 0, "", Empty},
		{"pdf by name", "a.pdf", 5, "words", Other},
		{"png by name", "a.PNG", 5, "words", Other},
		{"epub by name", "a.epub", 40000, epubHead, Book},
		{"epub upper case name", "A.EPUB", 40000, "PK\x03\x04 anything", Book},
		{"epub name that is not a zip", "a.epub", 5, "words", Other},
		{"epub name with a binary zip start", "a.epub", 5, "PK\x03\x04\x00\x00", Book},
		{"epub by signature, no extension", "book", 40000, epubHead, Book},
		{"epub by signature, odd extension", "book.bin", 40000, epubHead, Book},
		{"zip that is not an epub", "a.bin", 40000, "PK\x03\x04\x14\x00\x00\x00\x08\x00data.txt", Other},
		{"epub mimetype named zip stays an archive", "a.zip", 40000, epubHead, Other},
		{"too large epub", "a.epub", MaxSize + 1, epubHead, TooLarge},
		{"empty epub", "a.epub", 0, "", Empty},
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

func TestJSONIsReadable(t *testing.T) {
	if !JSON.Readable() {
		t.Error("JSON is not readable")
	}
}

func TestDetectLeavesTheSampleAlone(t *testing.T) {
	head := bytes.Repeat([]byte("é"), 10)
	Detect("a.txt", 100, head)
	if !bytes.Equal(head, bytes.Repeat([]byte("é"), 10)) {
		t.Error("Detect changed its input")
	}
}

func TestBookIsReadable(t *testing.T) {
	if !Book.Readable() {
		t.Error("Book is not readable")
	}
}
