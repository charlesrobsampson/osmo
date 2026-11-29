package doc

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func parseMD(t *testing.T, in string) *Document {
	t.Helper()
	d, err := ParseMarkdown(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// paragraphs renders each paragraph as its words joined by single spaces.
func paragraphs(d *Document) []string {
	var out []string
	for i := 0; i < d.ParagraphCount(); i++ {
		sp, _ := d.Paragraph(i)
		var ws []string
		for p := sp.Start; p < sp.End; p++ {
			w, _ := d.Word(p)
			ws = append(ws, w.Text)
		}
		out = append(out, strings.Join(ws, " "))
	}
	return out
}

func TestMarkdownParagraphs(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"blank", "\n\n  \n", nil},
		{"plain", "Hello world.\n\nNext one.", []string{"Hello world.", "Next one."}},
		{"soft break", "one\ntwo\nthree", []string{"one two three"}},
		{"hard break", "one  \ntwo\\\nthree", []string{"one two three"}},
		{"emphasis", "a *b* **c** _d_ __e__ ***f***", []string{"a b c d e f"}},
		{"code span", "run `go test` now", []string{"run go test now"}},
		{"link label only", "see [the docs](https://x.y/z \"t\") now", []string{"see the docs now"}},
		{"reference link", "see [the docs][d] now\n\n[d]: https://x.y/z", []string{"see the docs now"}},
		{"autolink", "see <https://x.y/z> now", []string{"see https://x.y/z now"}},
		{"nested emphasis in link", "[*a* **b**](u)", []string{"a b"}},
		{"escapes", `a \*b\* c \\ d`, []string{`a *b* c \ d`}},
		{"entities", "a &amp; b &copy; c", []string{"a & b © c"}},
		{"inline html dropped", "a <b>bold</b> c", []string{"a bold c"}},
		{"unknown tag is text", "4 cards for: <request>", []string{"4 cards for: <request>"}},
		{"unknown tags with attributes and closing", "<home> and <id> and <product x=\"1\"> and </product>", []string{"<home> and <id> and <product x=\"1\"> and </product>"}},
		{"br kbd and comment keep handling", "a<br>b <kbd>x</kbd> <!-- c --> d<br/>e", []string{"a b x d e"}},
		{"html block dropped", "a\n\n<div>\nhidden\n</div>\n\nb", []string{"a", "b"}},
		{"thematic break", "a\n\n---\n\nb", []string{"a", "b"}},
		{"bullets", "- one\n- two\n- three", []string{"one", "two", "three"}},
		{"ordered", "1. one\n2. two", []string{"one", "two"}},
		{"loose list", "- one\n\n- two", []string{"one", "two"}},
		{"nested list", "- a\n  - b\n    - c\n- d", []string{"a", "b", "c", "d"}},
		{"quote in list in quote", "> - a\n>   > b\n> - c", []string{"a", "b", "c"}},
		{"list item two paragraphs", "- one\n\n  more", []string{"one", "more"}},
		{"crlf", "a b\r\n\r\nc d\r\n", []string{"a b", "c d"}},
		{"cr", "a b\r\rc d", []string{"a b", "c d"}},
		{"invalid utf8", "a \xff b", []string{"a � b"}},
		{"em-dash", "wait—what", []string{"wait— what"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := paragraphs(parseMD(t, tt.in))
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("paragraphs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMarkdownSentences(t *testing.T) {
	d := parseMD(t, "# Title\n\nOne. Two!\n\n- Three. Four.")
	want := []string{"Title", "One.", "Two!", "Three.", "Four."}
	if got := sentences(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("sentences = %q, want %q", got, want)
	}
}

type wantHeading struct {
	Level  int
	Title  string
	Pos    int
	Parent int
}

func headings(d *Document) []wantHeading {
	var out []wantHeading
	for _, h := range d.headings {
		out = append(out, wantHeading{h.Level, h.Title, h.Pos, h.Parent})
	}
	return out
}

func TestMarkdownHeadings(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []wantHeading
		para []string
	}{
		{"atx levels", "# A\n## B\n### C\n#### D\n##### E\n###### F\n####### not\n",
			[]wantHeading{{1, "A", 0, -1}, {2, "B", 1, 0}, {3, "C", 2, 1}, {4, "D", 3, 2}, {5, "E", 4, 3}, {6, "F", 5, 4}},
			[]string{"A", "B", "C", "D", "E", "F", "####### not"}},
		{"setext", "Big title\n=========\n\nSmall one\n---------\n\ntext here",
			[]wantHeading{{1, "Big title", 0, -1}, {2, "Small one", 2, 0}},
			[]string{"Big title", "Small one", "text here"}},
		{"mixed with text", "intro words\n\n# One\n\nbody of one\n\n## Sub\n\nsub body\n\n# Two\n\nlast",
			[]wantHeading{{1, "One", 2, -1}, {2, "Sub", 6, 0}, {1, "Two", 9, -1}},
			[]string{"intro words", "One", "body of one", "Sub", "sub body", "Two", "last"}},
		{"skipped level", "# A\n\n### C\n\n## B",
			[]wantHeading{{1, "A", 0, -1}, {3, "C", 1, 0}, {2, "B", 2, 0}}, nil},
		{"starts deep", "### C\n\n# A\n\n#### D",
			[]wantHeading{{3, "C", 0, -1}, {1, "A", 1, -1}, {4, "D", 2, 1}}, nil},
		{"siblings", "# A\n## B\n## C\n### D\n## E",
			[]wantHeading{{1, "A", 0, -1}, {2, "B", 1, 0}, {2, "C", 2, 0}, {3, "D", 3, 2}, {2, "E", 4, 0}}, nil},
		{"inline markup in title", "# The *big* [`code`](u) idea #",
			[]wantHeading{{1, "The big code idea", 0, -1}}, []string{"The big code idea"}},
		{"empty heading", "text\n\n#\n\nmore",
			[]wantHeading{{1, "", 1, -1}}, []string{"text", "more"}},
		{"heading in quote and list", "> # Q\n\n- ## L",
			[]wantHeading{{1, "Q", 0, -1}, {2, "L", 1, 0}}, nil},
		{"heading ends sentence", "# Hi there\nNo period",
			[]wantHeading{{1, "Hi there", 0, -1}}, []string{"Hi there", "No period"}},
		{"hash without space is text", "#tag", nil, []string{"#tag"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parseMD(t, tt.in)
			if got := headings(d); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("headings = %+v, want %+v", got, tt.want)
			}
			if tt.para != nil {
				if got := paragraphs(d); !reflect.DeepEqual(got, tt.para) {
					t.Fatalf("paragraphs = %q, want %q", got, tt.para)
				}
			}
		})
	}
}

func TestMarkdownBlocks(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		blocks []Block
		para   []string
	}{
		{"table", "before\n\n| a | b |\n|---|:-:|\n| *1* | 2 |\n\nafter",
			[]Block{{Kind: BlockTable, Pos: 1, Raw: "| a | b |\n|---|:-:|\n| *1* | 2 |"}},
			[]string{"before", "after"}},
		{"table at end", "x\n\n| a |\n|---|\n| 1 |",
			[]Block{{Kind: BlockTable, Pos: 1, Raw: "| a |\n|---|\n| 1 |"}}, []string{"x"}},
		{"table without outer pipes", "a | b\n--|--\n1 | 2\n",
			[]Block{{Kind: BlockTable, Pos: 0, Raw: "a | b\n--|--\n1 | 2"}}, nil},
		{"header-only table", "| a | b |\n|---|---|\n\ntext",
			[]Block{{Kind: BlockTable, Pos: 0, Raw: "| a | b |\n|---|---|"}}, []string{"text"}},
		{"table in quote", "> | a |\n> |---|\n> | 1 |\n",
			[]Block{{Kind: BlockTable, Pos: 0, Raw: "| a |\n|---|\n| 1 |"}}, nil},
		{"table right after paragraph", "text\n| a | b |\n|---|---|\n| 1 | 2 |",
			[]Block{{Kind: BlockTable, Pos: 1, Raw: "| a | b |\n|---|---|\n| 1 | 2 |"}}, []string{"text"}},
		{"table after multi-line paragraph", "one\ntwo\n| a |\n|---|\n| 1 |\n\nafter",
			[]Block{{Kind: BlockTable, Pos: 2, Raw: "| a |\n|---|\n| 1 |"}}, []string{"one two", "after"}},
		{"table without pipes after paragraph", "x\na | b\n--|--\n1 | 2",
			[]Block{{Kind: BlockTable, Pos: 1, Raw: "a | b\n--|--\n1 | 2"}}, []string{"x"}},
		{"table in list item after text", "- item\n  | a | b |\n  |---|---|\n  | 1 | 2 |",
			[]Block{{Kind: BlockTable, Pos: 1, Raw: "| a | b |\n|---|---|\n| 1 | 2 |"}}, []string{"item"}},
		{"table in quote after text", "> q\n> | a |\n> |---|\n> | 1 |",
			[]Block{{Kind: BlockTable, Pos: 1, Raw: "| a |\n|---|\n| 1 |"}}, []string{"q"}},
		{"backtick fence", "one\n\n```go\nfmt.Println(1)\n```\n\ntwo",
			[]Block{{Kind: BlockCode, Lang: "go", Pos: 1, Raw: "fmt.Println(1)\n"}}, []string{"one", "two"}},
		{"tilde fence no info", "~~~\nraw *text*\n~~~",
			[]Block{{Kind: BlockCode, Pos: 0, Raw: "raw *text*\n"}}, nil},
		{"unclosed fence", "a\n\n```sh\nls\n",
			[]Block{{Kind: BlockCode, Lang: "sh", Pos: 1, Raw: "ls\n"}}, []string{"a"}},
		{"empty fence", "```\n```",
			[]Block{{Kind: BlockCode, Pos: 0, Raw: ""}}, nil},
		{"info with attributes", "```python title=x\nprint(1)\n```",
			[]Block{{Kind: BlockCode, Lang: "python", Pos: 0, Raw: "print(1)\n"}}, nil},
		{"indented code", "para\n\n    indented\n    code\n\nafter",
			[]Block{{Kind: BlockCode, Pos: 1, Raw: "indented\ncode\n"}}, []string{"para", "after"}},
		{"mermaid", "```mermaid\ngraph TD; A-->B\n```",
			[]Block{{Kind: BlockDiagram, Lang: "mermaid", Pos: 0, Raw: "graph TD; A-->B\n"}}, nil},
		{"plantuml", "x\n\n```plantuml\n@startuml\nA -> B\n@enduml\n```",
			[]Block{{Kind: BlockDiagram, Lang: "plantuml", Pos: 1, Raw: "@startuml\nA -> B\n@enduml\n"}}, []string{"x"}},
		{"dot", "```dot\ndigraph { a -> b }\n```",
			[]Block{{Kind: BlockDiagram, Lang: "dot", Pos: 0, Raw: "digraph { a -> b }\n"}}, nil},
		{"diagram name case", "```Mermaid\ngraph\n```",
			[]Block{{Kind: BlockDiagram, Lang: "mermaid", Pos: 0, Raw: "graph\n"}}, nil},
		{"dotted is not dot", "```dotnet\nx\n```",
			[]Block{{Kind: BlockCode, Lang: "dotnet", Pos: 0, Raw: "x\n"}}, nil},
		{"standalone image", "a\n\n![A cat](cat.png \"Tom\")\n\nb",
			[]Block{{Kind: BlockImage, Pos: 1, Raw: `![A cat](cat.png "Tom")`}}, []string{"a", "b"}},
		{"image no alt", "![](x.png)",
			[]Block{{Kind: BlockImage, Pos: 0, Raw: "![](x.png)"}}, nil},
		{"inline image splits paragraph", "before ![alt text](p.png) after words",
			[]Block{{Kind: BlockImage, Pos: 1, Raw: "![alt text](p.png)"}}, []string{"before", "after words"}},
		{"image in link", "[![logo](l.png)](https://x.y) tail",
			[]Block{{Kind: BlockImage, Pos: 0, Raw: "![logo](l.png)"}}, []string{"tail"}},
		{"two images", "a ![x](1.png) b ![y](2.png) c",
			[]Block{{Kind: BlockImage, Pos: 1, Raw: "![x](1.png)"}, {Kind: BlockImage, Pos: 2, Raw: "![y](2.png)"}},
			[]string{"a", "b", "c"}},
		{"code in list", "- item\n\n  ```go\n  x := 1\n  ```\n\n- next",
			[]Block{{Kind: BlockCode, Lang: "go", Pos: 1, Raw: "x := 1\n"}}, []string{"item", "next"}},
		{"code span is not a block", "use `x` here", nil, []string{"use x here"}},
		{"order", "# H\n\n```a\n1\n```\n\ntext\n\n![i](i.png)\n\n| t |\n|---|\n| 1 |",
			[]Block{{Kind: BlockCode, Lang: "a", Pos: 1, Raw: "1\n"}, {Kind: BlockImage, Pos: 2, Raw: "![i](i.png)"}, {Kind: BlockTable, Pos: 2, Raw: "| t |\n|---|\n| 1 |"}},
			[]string{"H", "text"}},
		{"two blocks before first word", "```x\n1\n```\n\n```y\n2\n```\n\nword",
			[]Block{{Kind: BlockCode, Lang: "x", Pos: 0, Raw: "1\n"}, {Kind: BlockCode, Lang: "y", Pos: 0, Raw: "2\n"}},
			[]string{"word"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parseMD(t, tt.in)
			if !reflect.DeepEqual(d.blocks, tt.blocks) {
				t.Fatalf("blocks = %+v, want %+v", d.blocks, tt.blocks)
			}
			if tt.para != nil {
				if got := paragraphs(d); !reflect.DeepEqual(got, tt.para) {
					t.Fatalf("paragraphs = %q, want %q", got, tt.para)
				}
			}
		})
	}
}

func TestMarkdownFrontMatter(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"yaml", "---\ntitle: X\ntags: [a]\n---\n\nBody here.", []string{"Body here."}},
		{"dots close", "---\ntitle: X\n...\nBody", []string{"Body"}},
		{"crlf", "---\r\ntitle: X\r\n---\r\nBody", []string{"Body"}},
		{"bom", "\xef\xbb\xbf---\ntitle: X\n---\nBody", []string{"Body"}},
		{"empty", "---\n---\nBody", []string{"Body"}},
		{"unclosed is not front matter", "---\ntitle: X\n\nBody", []string{"title: X", "Body"}},
		{"not at start", "Intro\n\n---\ntitle: X\n---\n\nBody", []string{"Intro", "title: X", "Body"}},
		{"leading blank line", "\n---\na: b\n---\nBody", []string{"a: b", "Body"}},
		{"four dashes", "----\na: b\n----\nBody", []string{"a: b", "Body"}},
		{"only front matter", "---\na: b\n---", nil},
		{"heading in front matter ignored", "---\n# not a heading\n---\n# Real", []string{"Real"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parseMD(t, tt.in)
			if got := paragraphs(d); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("paragraphs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMarkdownTextHasNoStructure(t *testing.T) {
	d, err := ParseText(strings.NewReader("# not a heading\n\n```\nnot a block\n```"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.headings) != 0 || len(d.blocks) != 0 {
		t.Fatalf("ParseText gave headings %v blocks %v", d.headings, d.blocks)
	}
}

func TestParseMarkdownReadError(t *testing.T) {
	want := errors.New("boom")
	if _, err := ParseMarkdown(iotest.ErrReader(want)); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}
