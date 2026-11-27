package config

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestParseArrangeRows(t *testing.T) {
	tests := []struct {
		name, text string
		want       *Arrangement
		wantErr    string
	}{
		{"a stack", `{"arrange": {"rows": [["tree"], ["reader", "stats"], ["keys"]], "tall": {"tree": 4}}}`,
			&Arrangement{Rows: [][]string{{"tree"}, {"reader", "stats"}, {"keys"}}, Tall: map[string]int{"tree": 4}}, ""},
		{"the natural rows say nothing", `{"arrange": {"rows": [["tree", "reader", "stats"], ["keys"]]}}`, nil, ""},
		{"zero heights say nothing", `{"arrange": {"tall": {"keys": 0}}}`, nil, ""},
		{"a row left out", `{"arrange": {"rows": [["reader", "tree"], ["keys"]]}}`, nil, "rows must list keys, reader, stats, tree once each"},
		{"a pane twice", `{"arrange": {"rows": [["reader", "tree", "tree", "stats"], ["keys"]]}}`, nil, "once each"},
		{"an empty row", `{"arrange": {"rows": [["reader", "tree", "stats", "keys"], []]}}`, nil, "empty row"},
		{"rows with the old row", `{"arrange": {"rows": [["reader", "tree", "stats", "keys"]], "row": ["tree", "reader", "stats"]}}`, nil, "rows replaces row"},
		{"rows with the old keys_top", `{"arrange": {"rows": [["reader", "tree", "stats", "keys"]], "keys_top": true}}`, nil, "rows replaces row"},
		{"a row's height", `{"arrange": {"height": {"reader": 12, "tree": 5}}}`,
			&Arrangement{Height: map[string]int{"reader": 12, "tree": 5}}, ""},
		{"a row of no height", `{"arrange": {"height": {"tree": 0}}}`, nil, "height.tree: 0 is out of range"},
		{"a height for no pane", `{"arrange": {"height": {"rule": 3}}}`, nil, `height: "rule" is not one of`},
		{"a row under one row", `{"arrange": {"height": {"tree": -2}}}`, nil, "height.tree: -2 is out of range"},
		{"a row over the most", `{"arrange": {"height": {"tree": 1001}}}`, nil, "height.tree: 1001 is out of range"},
		{"the reader has no height", `{"arrange": {"tall": {"reader": 3}}}`, nil, `tall: "reader" is not one of`},
		{"height out of range", `{"arrange": {"tall": {"tree": 5000}}}`, nil, "tall.tree: 5000 is out of range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.text))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !strings.Contains(err.Error(), "arrange") {
					t.Fatalf("err = %v, want %q naming arrange", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cfg.Arrange, tt.want) {
				t.Errorf("Arrange = %+v, want %+v", cfg.Arrange, tt.want)
			}
		})
	}
}

func TestSaveWritesRowsAndLoadsThemBack(t *testing.T) {
	text := arrangeFile
	rows := &Arrangement{Rows: [][]string{{"keys"}, {"reader", "tree"}, {"stats"}}, Grow: map[string]int{"tree": 3}, Tall: map[string]int{"stats": -2}, Height: map[string]int{"reader": 9}}
	cfg := Default()
	cfg.Preset, cfg.Arrange = "cockpit", rows
	text, err := saveText(t, &text, Snapshot{Config: cfg}, PartLayout, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"rows": [["keys"], ["reader", "tree"], ["stats"]]`, `"grow": {"tree": 3}`, `"tall": {"stats": -2}`, `"height": {"reader": 9}`} {
		if !strings.Contains(text, want) {
			t.Errorf("file lacks %s:\n%s", want, text)
		}
	}
	got, err := Parse([]byte(text))
	if err != nil || !reflect.DeepEqual(got.Arrange, rows) {
		t.Errorf("loaded %+v, %v", got.Arrange, err)
	}
}

func TestPropRowsSurviveSaveAndLoad(t *testing.T) {
	panes := []string{"tree", "reader", "stats", "keys"}
	rapid.Check(t, func(t *rapid.T) {
		order := rapid.Permutation(panes).Draw(t, "order")
		var rows [][]string
		for _, pane := range order {
			if len(rows) == 0 || rapid.Bool().Draw(t, "new row") {
				rows = append(rows, nil)
			}
			rows[len(rows)-1] = append(rows[len(rows)-1], pane)
		}
		if rapid.Bool().Draw(t, "natural") {
			rows = naturalRows
		}
		sizes := rapid.MapOf(rapid.SampledFrom(growPanes), rapid.IntRange(-maxGrow, maxGrow))
		heights := rapid.MapOf(rapid.SampledFrom(layoutPanes), rapid.IntRange(1, maxGrow))
		a := &Arrangement{Rows: rows, Grow: sizes.Draw(t, "grow"), Tall: sizes.Draw(t, "tall"), Height: heights.Draw(t, "height")}
		name := rapid.SampledFrom([]string{"", "mine"}).Draw(t, "name")
		cfg := Default()
		cfg.Preset, cfg.Arrange = "cockpit", a
		path, _ := startingFile(t, tempDir(t))
		if _, err := Save(path, Snapshot{Config: cfg}, PartLayout, name); err != nil {
			t.Fatal(err)
		}
		src, _ := os.ReadFile(path)
		got, err := Parse(src)
		if err != nil {
			t.Fatalf("does not load: %v\n%s", err, src)
		}
		have := got.Arrange
		if name != "" {
			have = got.Named.Layouts[name].Arrange
		}
		if want := a.normal(); !reflect.DeepEqual(have, want) {
			t.Fatalf("loaded %+v, saved %+v\n%s", have, want, src)
		}
	})
}

// Without rows a file's grow.keys is a height, so a width must keep its rows.
func TestKeysWidthOnTheNaturalRowsSurvivesTheFile(t *testing.T) {
	a := &Arrangement{Rows: naturalRows, Grow: map[string]int{"keys": 5}}
	text := arrangeFile
	text, err := saveText(t, &text, Snapshot{Config: func() Config { c := Default(); c.Preset, c.Arrange = "cockpit", a; return c }()}, PartLayout, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse([]byte(text))
	if err != nil || !reflect.DeepEqual(got.Arrange, a.normal()) || got.Arrange.Rows == nil {
		t.Errorf("loaded %+v, %v from\n%s", got.Arrange, err, text)
	}
}
