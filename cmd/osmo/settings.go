package main

import (
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/doc"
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
