package block

import (
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func cellText() *rapid.Generator[string] {
	return rapid.StringMatching(`[a-z日本 😀é|]{0,40}`)
}

func TestTablePropertiesFitTheWindow(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		cols := rapid.IntRange(1, 6).Draw(t, "cols")
		raw := []string{}
		for r := 0; r < rapid.IntRange(0, 12).Draw(t, "rows")+2; r++ {
			row := make([]string, cols)
			for i := range row {
				row[i] = strings.ReplaceAll(strings.ReplaceAll(cellText().Draw(t, "cell"), "|", ""), "\n", "")
			}
			raw = append(raw, "| "+strings.Join(row, " | ")+" |")
			if r == 0 {
				raw = append(raw, "|"+strings.Repeat("---|", cols))
			}
		}
		view := View{
			Width: rapid.IntRange(0, 50).Draw(t, "width"), Height: rapid.IntRange(0, 10).Draw(t, "height"),
			Row: rapid.IntRange(-2, 30).Draw(t, "row"), Col: rapid.IntRange(-2, 10).Draw(t, "col"),
			Unicode: rapid.Bool().Draw(t, "unicode"),
		}
		lines, limit := ParseTable(strings.Join(raw, "\n")).Lines(view)
		if len(lines) > view.Height {
			t.Fatalf("%d lines in a window %d high", len(lines), view.Height)
		}
		if limit.Row < 0 || limit.Col < 0 || limit.Col >= cols {
			t.Fatalf("max %+v out of range for %d columns", limit, cols)
		}
		for _, l := range lines {
			if w := width(l); w > view.Width {
				t.Fatalf("line %q is %d cells in a window %d wide", l.String(), w, view.Width)
			}
		}
	})
}

func TestTableFullGridRowsAreOneWidth(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		cols := rapid.IntRange(1, 5).Draw(t, "cols")
		var raw []string
		for r := 0; r < 4; r++ {
			row := make([]string, cols)
			for i := range row {
				row[i] = strings.ReplaceAll(cellText().Draw(t, "cell"), "|", "")
			}
			raw = append(raw, "| "+strings.Join(row, " | ")+" |")
			if r == 0 {
				raw = append(raw, "|"+strings.Repeat("---|", cols))
			}
		}
		lines, _ := ParseTable(strings.Join(raw, "\n")).Lines(View{Width: 10000, Height: 100})
		for _, l := range lines {
			if width(l) != width(lines[0]) {
				t.Fatalf("rows differ in width:\n%s", render(lines))
			}
		}
	})
}

func TestCodePropertiesFitTheWindow(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		raw := rapid.StringMatching(`([a-z0-9 "'/*#日\t(){}]{0,50}\n){0,15}`).Draw(t, "raw")
		lang := rapid.SampledFrom([]string{"", "go", "py", "sh", "c", "sql", "json"}).Draw(t, "lang")
		src := Highlight(raw, lang)
		for i, l := range src {
			if strings.Contains(l.String(), "\n") {
				t.Fatalf("line %d holds a newline", i)
			}
		}
		view := View{Width: rapid.IntRange(0, 40).Draw(t, "width"), Height: rapid.IntRange(0, 8).Draw(t, "height"),
			Row: rapid.IntRange(-2, 20).Draw(t, "row"), Col: rapid.IntRange(-2, 60).Draw(t, "col")}
		lines, limit := Code(src, view)
		if len(lines) > view.Height || limit.Row < 0 || limit.Col < 0 {
			t.Fatalf("%d lines for height %d, max %+v", len(lines), view.Height, limit)
		}
		for _, l := range lines {
			if width(l) > view.Width {
				t.Fatalf("line %q wider than %d", l.String(), view.Width)
			}
		}
	})
}

func TestCodeWrapGivesBackTheSource(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		raw := rapid.StringMatching(`([a-z0-9 "'/*#日\t(){}.,;:-]{0,60}\n){0,6}`).Draw(t, "raw")
		src := Highlight(raw, rapid.SampledFrom([]string{"", "go", "py"}).Draw(t, "lang"))
		digits := len(strconv.Itoa(len(src)))
		gutter := digits + 3
		view := View{Width: gutter + rapid.IntRange(2, 30).Draw(t, "room"), Height: 1000}
		rows, limit := Code(src, view)
		if limit.Col != 0 {
			t.Fatalf("code does not scroll sideways, max %+v", limit)
		}
		var got []string
		for _, r := range rows {
			if width(r) > view.Width {
				t.Fatalf("row %q wider than %d", r.String(), view.Width)
			}
			text := r.String()[len(r[0].Text):]
			if strings.TrimSpace(r[0].Text[:digits]) != "" {
				got = append(got, text)
			} else {
				got[len(got)-1] += text
			}
		}
		for i, l := range src {
			if strings.ReplaceAll(got[i], " ", "") != strings.ReplaceAll(l.String(), " ", "") {
				t.Fatalf("line %d: wrapped back %q, source %q", i, got[i], l.String())
			}
		}
	})
}

func TestHighlightKeepsTheText(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		raw := rapid.StringMatching(`([a-z0-9 "'/*#日(){}`+"`"+`]{0,50}\n){0,10}`).Draw(t, "raw")
		lang := rapid.SampledFrom([]string{"", "go", "py", "js", "sh", "c", "sql", "json", "rust"}).Draw(t, "lang")
		var got []string
		for _, l := range Highlight(raw, lang) {
			got = append(got, l.String())
		}
		if want := strings.TrimRight(raw, "\n"); strings.Join(got, "\n") != want {
			t.Fatalf("text changed:\n%q\n%q", strings.Join(got, "\n"), want)
		}
	})
}
