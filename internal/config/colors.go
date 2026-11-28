package config

import "strings"

// colorsGroup is the key of the object that holds one color per role.
const colorsGroup = "colors"

// Colors are 256-color numbers, 0 to 255, one per role. Word alone may be -1,
// the terminal's own color. Bold, underline and reverse video are not here:
// they work on every terminal and stay as the reader draws them.
type Colors struct {
	Word, Pivot, Guide, Context, Status, Title, Keyword, String, Number, Comment, Frame int
	TreeNumbers, TreeNumberCurrent                                                      int
	Decision, Guess                                                                     int
}

func defaultColors() Colors {
	return Colors{
		Word: -1, Pivot: 1,
		Guide: 244, Context: 244, Status: 244, Title: 244, Comment: 244, Frame: 244,
		Keyword: 5, String: 2, Number: 6,
		TreeNumbers: 244, TreeNumberCurrent: 1,
		Decision: 3, Guess: 6,
	}
}

// Role is one color and the key it has in the file.
type Role struct {
	Name   string
	Number int
}

// Roles lists every color in the order of the file.
func (c Colors) Roles() []Role {
	cfg := Config{Colors: c}
	roles := make([]Role, len(colorOptions))
	for i, o := range colorOptions {
		roles[i] = Role{strings.TrimPrefix(o.key, colorsGroup+"."), *o.ptr(&cfg).(*int)}
	}
	return roles
}

var colorOptions = []option{
	{"colors.word", "The word outside its pivot letter. -1 is the terminal's own color.",
		func(c *Config) any { return &c.Colors.Word }, -1, 255, nil},
	{"colors.pivot", "The pivot letter, which the eye rests on.",
		func(c *Config) any { return &c.Colors.Pivot }, 0, 255, nil},
	{"colors.guide", "The guide marks above and below the word.",
		func(c *Config) any { return &c.Colors.Guide }, 0, 255, nil},
	{"colors.context", "The words around the current one in ticker and scroll.",
		func(c *Config) any { return &c.Colors.Context }, 0, 255, nil},
	{"colors.status", "The section and progress rows.",
		func(c *Config) any { return &c.Colors.Status }, 0, 255, nil},
	{"colors.title", "The first row, with the name of the document.",
		func(c *Config) any { return &c.Colors.Title }, 0, 255, nil},
	{"colors.keyword", "Keywords in a code block.",
		func(c *Config) any { return &c.Colors.Keyword }, 0, 255, nil},
	{"colors.string", "Strings in a code block.",
		func(c *Config) any { return &c.Colors.String }, 0, 255, nil},
	{"colors.number", "Numbers in a code block.",
		func(c *Config) any { return &c.Colors.Number }, 0, 255, nil},
	{"colors.comment", "Comments in a code block, its line numbers, and the rules of a table.",
		func(c *Config) any { return &c.Colors.Comment }, 0, 255, nil},
	{"colors.frame", "The lines between panes, and the mark of the pane that has the keys.",
		func(c *Config) any { return &c.Colors.Frame }, 0, 255, nil},
	{"colors.tree_numbers", "The relative numbers in the tree.",
		func(c *Config) any { return &c.Colors.TreeNumbers }, 0, 255, nil},
	{"colors.tree_number_current", "The 0 on the selected row of the tree.",
		func(c *Config) any { return &c.Colors.TreeNumberCurrent }, 0, 255, nil},
	{"colors.decision", "A turn in a followed conversation that needs a decision, because its author said so.",
		func(c *Config) any { return &c.Colors.Decision }, 0, 255, nil},
	{"colors.guess", "A turn in a followed conversation that a pattern of follow.patterns thinks needs a decision.",
		func(c *Config) any { return &c.Colors.Guess }, 0, 255, nil},
}
