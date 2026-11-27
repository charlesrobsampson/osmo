package main

import (
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func timingConfig(c config.Config) timing.Config {
	return timing.Config{
		WPM:           c.WPM,
		CommaMult:     c.CommaMult,
		SentenceMult:  c.SentenceMult,
		ParagraphMult: c.ParagraphMult,
		LongWordLen:   c.LongWordLen,
		LongWordMult:  c.LongWordMult,
		PartLen:       c.PartLen,
		BlockEstimate: seconds(c.BlockSeconds),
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
		},
	}
	opts.Arrangement = arrangementOf(c.Arrange)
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
	if len(c.Row) == len(a.Row) {
		for i, name := range c.Row {
			a.Row[i] = slotNamed(name)
		}
	}
	a.KeysTop = c.KeysTop
	if len(c.Grow) > 0 {
		a.Grow = map[layout.Slot]int{}
		for name, cells := range c.Grow {
			a.Grow[slotNamed(name)] = cells
		}
	}
	return &a
}

// arrangementFile is the arrangement as the file holds it, nil when the panes
// are as the preset has them.
func arrangementFile(a layout.Arrangement) *config.Arrangement {
	c := &config.Arrangement{KeysTop: a.KeysTop, Grow: map[string]int{}}
	for _, s := range a.Row {
		c.Row = append(c.Row, s.String())
	}
	for s, cells := range a.Grow {
		c.Grow[s.String()] = cells
	}
	return c
}

func slotNamed(name string) layout.Slot {
	for s := layout.SlotReader; s <= layout.SlotKeys; s++ {
		if s.String() == name {
			return s
		}
	}
	return 0
}
