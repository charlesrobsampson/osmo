package config

import (
	"math"
	"slices"
)

// Config is every setting the file can hold. Values are plain numbers and
// names so the package stays below the reader; the program turns them into the
// reader's own types.
type Config struct {
	WPM               int
	CommaMult         float64
	ClauseMult        float64
	SentenceMult      float64
	ParagraphMult     float64
	LongWordLen       int
	LongWordMult      float64
	PartLen           int
	BlockSeconds      float64
	LongSentenceWords int

	Long        string
	LongLen     int
	Mode        string
	Preset      string
	Layout      string // a layout saved by name, or empty
	Theme       string // a theme saved by name, or empty
	Library     string // the folder osmo -L lists, or empty; ~ is the home directory
	Title       string
	TreeNumbers string // off or relative
	Color       string
	AltScreen   string

	SaveSeconds float64

	BlockTable   string
	BlockCode    string
	BlockImage   string
	BlockDiagram string

	// Keys is nil when the file has no keys section; KeyBindings gives the
	// default then.
	Keys *Keys

	// Follow is nil when the file has no follow section; FollowPatterns gives
	// the default then.
	Follow *Follow

	// FollowShow is how much of an agent transcript is read: text, tools or all.
	FollowShow string

	// FollowSpeaker is how a conversation says who spoke: words, label or off.
	FollowSpeaker string

	// FollowTimestamps is on or off: whether the tree and the reader show when each turn was said.
	FollowTimestamps string

	// ReplyRole is the role of the turns the person adds with the reply key.
	ReplyRole string

	// LabelsAssumeRight is the seconds in a guessed turn after which it is
	// recorded as right when nobody labelled it; 0 turns that off.
	LabelsAssumeRight float64

	// LabelsKeepText is on or off: whether a label line holds the turn's words.
	LabelsKeepText string

	// Adapters is nil when the file has no adapters section; Mappings gives none then.
	Adapters *Adapters
	// Agent is nil when the file has no agent section; AgentProfiles gives none then.
	Agent *Agent

	Colors Colors

	// Arrange is how the reader moved panes away from the preset. nil is the
	// preset as it is.
	Arrange *Arrangement

	// Named is nil when the file saved no layout or theme by name.
	Named *Named
}

// Default is the config of a user with no file.
func Default() Config {
	return Config{
		WPM:               300,
		CommaMult:         1.5,
		ClauseMult:        1.75,
		SentenceMult:      2,
		ParagraphMult:     3,
		LongWordLen:       9,
		LongWordMult:      1.3,
		PartLen:           0,
		BlockSeconds:      10,
		LongSentenceWords: 40,
		Long:              "ticker",
		LongLen:           14,
		Mode:              "pivot",
		Preset:            "quiet",
		Title:             "name",
		TreeNumbers:       "off",
		Color:             "auto",
		AltScreen:         "auto",
		SaveSeconds:       30,
		FollowShow:        "text",
		FollowSpeaker:     "words",
		FollowTimestamps:  "on",
		ReplyRole:         "user",
		LabelsKeepText:    "on",
		BlockTable:        "pause",
		BlockCode:         "pause",
		BlockImage:        "pause",
		BlockDiagram:      "pause",
		Colors:            defaultColors(),
	}
}

// option is one setting. The table below is the only place a key, its
// comment and its limits are written, so the file, the checks and the
// template cannot drift apart.
type option struct {
	key  string
	doc  string
	ptr  func(*Config) any // *int, *float64 or *string
	min  float64
	max  float64
	enum []string
}

var (
	autoValues  = []string{"auto", "always", "never"}
	blockValues = []string{"pause", "skip"}
	noMax       = math.Inf(1)
)

// replyGroup is the key of the object that holds the reply options.
const replyGroup = "reply"

// labelsGroup is the key of the object that holds the label options.
const labelsGroup = "labels"

// blocksGroup is the key of the object that holds the per-kind block options.
const blocksGroup = "blocks"

var options = slices.Concat(fileOptions, colorOptions)

var fileOptions = []option{
	{"wpm", "Words per minute to start at. A saved speed for a document wins.",
		func(c *Config) any { return &c.WPM }, 1, 2000, nil},
	{"comma_mult", "How many times longer a word is shown after a comma, semicolon, colon or dash. 1 means no pause. See clause_mult for the clause pause.",
		func(c *Config) any { return &c.CommaMult }, 1, 100, nil},
	{"clause_mult", "The same for a word ending in a semicolon or colon, and for a lone \u00b7. Never less than the comma pause. 1 means no extra pause, and no pause inside long sentences.",
		func(c *Config) any { return &c.ClauseMult }, 1, 100, nil},
	{"long_sentence_words", "Words from which a sentence counts as long and gets a small pause after every 25 words that have no pause. 0 turns it off.",
		func(c *Config) any { return &c.LongSentenceWords }, 0, noMax, nil},
	{"sentence_mult", "The same for the last word of a sentence.",
		func(c *Config) any { return &c.SentenceMult }, 1, 100, nil},
	{"paragraph_mult", "The same for the last word of a paragraph.",
		func(c *Config) any { return &c.ParagraphMult }, 1, 100, nil},
	{"long_word_len", "Letters and digits from which a word counts as long and is shown longer. 0 turns it off.",
		func(c *Config) any { return &c.LongWordLen }, 0, noMax, nil},
	{"long_word_mult", "How many times longer a long word is shown.",
		func(c *Config) any { return &c.LongWordMult }, 1, 100, nil},
	{"part_len", "Width in cells at which a long token is split into parts shown one after the other. 0 shows every token whole.",
		func(c *Config) any { return &c.PartLen }, 0, noMax, nil},
	{"block_seconds", "Seconds allowed for each table, code, image or diagram block in the time left.",
		func(c *Config) any { return &c.BlockSeconds }, 0, noMax, nil},
	{"long", "How a long token such as a path or URL is shown: ticker (whole, part marked), split (part by part) or whole (one flash).",
		func(c *Config) any { return &c.Long }, 0, 0, []string{"ticker", "split", "whole"}},
	{"long_len", "Width in cells over which a token counts as long.",
		func(c *Config) any { return &c.LongLen }, 1, noMax, nil},
	{"mode", "How the reader draws the word: pivot, ticker, scroll or page.",
		func(c *Config) any { return &c.Mode }, 0, 0, []string{"pivot", "ticker", "scroll", "page"}},
	{"preset", "The layout to start in: bare, quiet, guided, dash, cockpit or pop.",
		func(c *Config) any { return &c.Preset }, 0, 0, []string{"bare", "quiet", "guided", "dash", "cockpit", "pop"}},
	{"layout", "A layout to start in: a preset, or one saved with :w -l -n name. Beats preset. Empty means the preset.",
		func(c *Config) any { return &c.Layout }, 0, 0, nil},
	{"theme", "Colors saved with :w -c -n name to start with. Beats colors. Empty means the colors given here.",
		func(c *Config) any { return &c.Theme }, 0, 0, nil},
	{"library", "A folder of documents that osmo --library (or -L) lists instead of the current directory. A leading ~ is your home directory. Empty means there is none.",
		func(c *Config) any { return &c.Library }, 0, 0, nil},
	{"title", "What the first row shows: name (the file name) or none.",
		func(c *Config) any { return &c.Title }, 0, 0, []string{"name", "none"}},
	{"tree_numbers", "Numbers in the tree: off, or relative, how many entries each is from the selected one, so 7j jumps to the entry marked 7.",
		func(c *Config) any { return &c.TreeNumbers }, 0, 0, []string{"off", "relative"}},
	{"color", "Colors: auto (on unless NO_COLOR is set or the terminal is dumb), always or never.",
		func(c *Config) any { return &c.Color }, 0, 0, autoValues},
	{"alt_screen", "Draw on the alternate screen so the scrollback is left as it was: auto, always or never.",
		func(c *Config) any { return &c.AltScreen }, 0, 0, autoValues},
	{"save_seconds", "Seconds between saves of the place in a document. It is also saved on quit.",
		func(c *Config) any { return &c.SaveSeconds }, 1, noMax, nil},
	{"follow.show", "How much of an agent's transcript osmo --follow reads: text (what was said), tools (and the tool calls and results as nested parts) or all (and thinking).",
		func(c *Config) any { return &c.FollowShow }, 0, 0, []string{"text", "tools", "all"}},
	{"follow.speaker", "How a followed conversation says who spoke each turn: words (from: <name> is read as the first words of the turn and counted), label (shown above the word, not read) or off. Names come from the conversation, else follow.names.",
		func(c *Config) any { return &c.FollowSpeaker }, 0, 0, []string{"words", "label", "off"}},
	{"follow.timestamps", "Whether a followed conversation shows when each turn was said: on (in the tree, and next to the speaker in the reader pane when follow.speaker is label) or off. Turns with no known time show none. A key toggles it while reading.",
		func(c *Config) any { return &c.FollowTimestamps }, 0, 0, []string{"on", "off"}},
	{"reply.role", "The role of a reply written with the reply key in a followed conversation file, for a file whose person is not user. osmo --role beats it.",
		func(c *Config) any { return &c.ReplyRole }, 0, 0, nil},
	{"labels.assume_right_after", "Seconds the reader may stay in a turn marked ? with no label before it is recorded as right, marked assumed and to be reviewed by a person. 0 turns it off, and then nothing is ever recorded without a key press.",
		func(c *Config) any { return &c.LabelsAssumeRight }, 0, noMax, nil},
	{"labels.keep_text", "Whether a recorded label holds the turn's full text (on) or only its place and the verdict (off). Labels are kept in labels.jsonl in the state directory.",
		func(c *Config) any { return &c.LabelsKeepText }, 0, 0, []string{"on", "off"}},
	{"blocks.table", "What the reader does at a table: pause (a placeholder in pivot and ticker; drawn in the text, and stopped at, in page and scroll) or skip (pass it, showing nothing).",
		func(c *Config) any { return &c.BlockTable }, 0, 0, blockValues},
	{"blocks.code", "The same for a code block.",
		func(c *Config) any { return &c.BlockCode }, 0, 0, blockValues},
	{"blocks.image", "The same for an image.",
		func(c *Config) any { return &c.BlockImage }, 0, 0, blockValues},
	{"blocks.diagram", "The same for a diagram (a fenced mermaid, plantuml or dot block).",
		func(c *Config) any { return &c.BlockDiagram }, 0, 0, blockValues},
}
