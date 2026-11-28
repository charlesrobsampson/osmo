package main

import (
	"slices"
	"time"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func timingConfig(c config.Config) timing.Config {
	return timing.Config{
		WPM:               c.WPM,
		CommaMult:         c.CommaMult,
		ClauseMult:        c.ClauseMult,
		SentenceMult:      c.SentenceMult,
		ParagraphMult:     c.ParagraphMult,
		LongWordLen:       c.LongWordLen,
		LongWordMult:      c.LongWordMult,
		PartLen:           c.PartLen,
		BlockEstimate:     seconds(c.BlockSeconds),
		LongSentenceWords: c.LongSentenceWords,
	}
}

// readerOptions turns the settings the file holds into the reader's own types.
// The file was checked when it was loaded, so a name that does not parse
// cannot happen and the zero value, the default, is left.
func readerOptions(c config.Config) tui.Options {
	long, _ := tui.ParseLong(c.Long)
	opts := tui.Options{
		Long:      long,
		LongLen:   c.LongLen,
		Mode:      c.Mode,
		Preset:    c.Preset,
		SaveEvery: seconds(c.SaveSeconds),
		Theme: tui.Theme{
			Word: c.Colors.Word, Pivot: c.Colors.Pivot, Guide: c.Colors.Guide,
			Context: c.Colors.Context, Status: c.Colors.Status, Title: c.Colors.Title,
			Keyword: c.Colors.Keyword, String: c.Colors.String, Number: c.Colors.Number,
			Comment: c.Colors.Comment, Frame: c.Colors.Frame,
			TreeNumbers: c.Colors.TreeNumbers, TreeNumberCurrent: c.Colors.TreeNumberCurrent,
			Decision: c.Colors.Decision, Guess: c.Colors.Guess,
		},
	}
	opts.Arrangement = arrangementOf(c.Arrange)
	if l, ok := c.SavedLayout(c.Layout); ok {
		opts.Layout, opts.Panes = c.Layout, l.Panes
	}
	opts.TreeNumbers = c.TreeNumbers == "relative"
	if c.Title == "none" {
		opts.TitleMode = tui.TitleNone
	}
	opts.Blocks = tui.BlockSettings{}
	for kind, name := range map[doc.BlockKind]string{
		doc.BlockTable: c.BlockTable, doc.BlockCode: c.BlockCode,
		doc.BlockImage: c.BlockImage, doc.BlockDiagram: c.BlockDiagram,
	} {
		opts.Blocks[kind], _ = tui.ParseBlockMode(name)
	}
	return opts
}

// arrangementOf turns the file's pane arrangement into the reader's. The file
// was checked when it was loaded.
func arrangementOf(c *config.Arrangement) *layout.Arrangement {
	if c == nil {
		return nil
	}
	a := layout.Natural()
	oldForm := len(c.Rows) == 0
	switch {
	case !oldForm:
		a.Rows = nil
		for _, row := range c.Rows {
			a.Rows = append(a.Rows, slotsNamed(row))
		}
	case len(c.Row) > 0 || c.KeysTop:
		row := slotsNamed(c.Row)
		if len(row) == 0 {
			row = a.Rows[0]
		}
		a.Rows = [][]layout.Slot{row, {layout.SlotKeys}}
		if c.KeysTop {
			a.Rows[0], a.Rows[1] = a.Rows[1], a.Rows[0]
		}
	}
	for name, cells := range c.Grow {
		// Before rows, the keys could only be alone, and grow.keys was their height.
		into := &a.Grow
		if oldForm && name == "keys" {
			into = &a.Tall
		}
		if *into == nil {
			*into = map[layout.Slot]int{}
		}
		(*into)[slotNamed(name)] = cells
	}
	for name, cells := range c.Tall {
		if a.Tall == nil {
			a.Tall = map[layout.Slot]int{}
		}
		a.Tall[slotNamed(name)] = cells
	}
	for name, cells := range c.Height {
		if a.Height == nil {
			a.Height = map[layout.Slot]int{}
		}
		a.Height[slotNamed(name)] = cells
	}
	return &a
}

func slotsNamed(names []string) []layout.Slot {
	var out []layout.Slot
	for _, name := range names {
		out = append(out, slotNamed(name))
	}
	return out
}

// arrangementFile is the arrangement as the file holds it. Panes that are one
// row of the tree, reader and stats with the keys alone above or below are
// written the way files were before rows, so that an older osmo can read them.
func arrangementFile(a layout.Arrangement) *config.Arrangement {
	keys := []layout.Slot{layout.SlotKeys}
	c := &config.Arrangement{Grow: map[string]int{}}
	for s, cells := range a.Grow {
		c.Grow[s.String()] = cells
	}
	onlyKeysTall := len(a.Tall) == 0 || len(a.Tall) == 1 && a.Tall[layout.SlotKeys] != 0
	if len(a.Rows) == 2 && onlyKeysTall && len(a.Height) == 0 && a.Grow[layout.SlotKeys] == 0 {
		for i, row := range a.Rows {
			if slices.Equal(row, keys) {
				c.KeysTop = i == 0
				c.Row = slotNames(a.Rows[1-i])
				if cells, ok := a.Tall[layout.SlotKeys]; ok {
					c.Grow["keys"] = cells
				}
				return c
			}
		}
	}
	for _, row := range a.Rows {
		c.Rows = append(c.Rows, slotNames(row))
	}
	c.Tall = map[string]int{}
	for s, cells := range a.Tall {
		c.Tall[s.String()] = cells
	}
	c.Height = map[string]int{}
	for s, cells := range a.Height {
		c.Height[s.String()] = cells
	}
	return c
}

func slotNames(row []layout.Slot) []string {
	names := make([]string, len(row))
	for i, s := range row {
		names[i] = s.String()
	}
	return names
}

func slotNamed(name string) layout.Slot {
	for s := layout.SlotReader; s <= layout.SlotKeys; s++ {
		if s.String() == name {
			return s
		}
	}
	return 0
}
