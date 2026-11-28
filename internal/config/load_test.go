package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	tests := []struct {
		name string
		file *string // nil means no file
		want func(*Config)
	}{
		{"missing file", nil, func(*Config) {}},
		{"empty file", ptr(""), func(*Config) {}},
		{"empty object", ptr("{}"), func(*Config) {}},
		{"only comments", ptr("// nothing\n/* here */\n"), func(*Config) {}},
		{"comments around an empty object", ptr("// a\n{ /* b */ }\n// c"), func(*Config) {}},
		{"one key", ptr(`{"wpm": 450}`), func(c *Config) { c.WPM = 450 }},
		{"keys and comments", ptr("{\n// speed\n\"wpm\": 120, /* x */ \"long\": \"split\"\n}"), func(c *Config) { c.WPM, c.Long = 120, "split" }},
		{"block kinds", ptr(`{"blocks": {"image": "skip"}}`), func(c *Config) { c.BlockImage = "skip" }},
		{"one color", ptr(`{"colors": {"pivot": 33}}`), func(c *Config) { c.Colors.Pivot = 33 }},
		{"frame color", ptr(`{"colors": {"frame": 99}}`), func(c *Config) { c.Colors.Frame = 99 }},
		{"tree number colors", ptr(`{"colors": {"tree_numbers": 99, "tree_number_current": 33}}`), func(c *Config) { c.Colors.TreeNumbers, c.Colors.TreeNumberCurrent = 99, 33 }},
		{"colors at both ends of the range", ptr(`{"colors": {"guide": 0, "context": 255}}`), func(c *Config) { c.Colors.Guide, c.Colors.Context = 0, 255 }},
		{"the terminal's own color for word", ptr(`{"colors": {"word": -1}}`), func(c *Config) { c.Colors.Word = -1 }},
		{"a color for word", ptr(`{"colors": {"word": 250}}`), func(c *Config) { c.Colors.Word = 250 }},
		{"colors beside blocks", ptr(`{"colors": {"keyword": 9}, "blocks": {"code": "skip"}}`), func(c *Config) { c.Colors.Keyword, c.BlockCode = 9, "skip" }},
		{"whole number with a fraction part of zero", ptr(`{"wpm": 450.0}`), func(c *Config) { c.WPM = 450 }},
		{"exponent", ptr(`{"wpm": 3e2}`), func(*Config) {}},
		{"float option", ptr(`{"comma_mult": 2.5}`), func(c *Config) { c.CommaMult = 2.5 }},
		{"clause multiplier", ptr(`{"clause_mult": 2.25}`), func(c *Config) { c.ClauseMult = 2.25 }},
		{"long sentence words", ptr(`{"long_sentence_words": 0}`), func(c *Config) { c.LongSentenceWords = 0 }},
		{"a library folder", ptr(`{"library": "~/docs/reading"}`), func(c *Config) { c.Library = "~/docs/reading" }},
		{"url in a string is not a comment", ptr(`{"title": "name"} // "http://x"`), func(*Config) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if tt.file != nil {
				if err := os.WriteFile(path, []byte(*tt.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want := Default()
			tt.want(&want)
			got, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name, text string
		want       string // the whole message after the file name
	}{
		{"syntax", "{\n  \"wpm\": 300,\n  \"long\" \"split\"\n}", ":3:"},
		{"missing value at the end", "{\n\"wpm\": 300,\n", ":3:"},
		{"not an object", "[1]", ":1: want an object"},
		{"text after the object", "{}\n\n{}", ":3: unexpected text"},
		{"wrong type", "{\n\"wpm\": \"fast\"\n}", ":2: wpm: want a whole number"},
		{"fraction for a whole number", `{"wpm": 1.5}`, ":1: wpm: want a whole number"},
		{"huge number", `{"long_len": 1e30}`, ":1: long_len: 1e+30 is too large: must be at most 2147483647"},
		{"text for a float", `{"comma_mult": true}`, ":1: comma_mult: want a number"},
		{"clause below range", `{"clause_mult": 0.5}`, ":1: clause_mult: 0.5 is out of range: must be from 1 to 100"},
		{"long sentence below range", `{"long_sentence_words": -3}`, ":1: long_sentence_words: -3 is too small: must be at least 0"},
		{"number for free text", `{"library": 3}`, ":1: library: want text"},
		{"number for text", `{"long": 3}`, ":1: long: want text, one of ticker, split, whole"},
		{"unknown key", "{\n\"wpm\": 300,\n\"speed\": 5\n}", ":3: speed: unknown key"},
		{"unknown key after a block comment", "{\n/* one\ntwo\nthree */\n\"speed\": 5\n}", ":5: speed: unknown key"},
		{"unknown block kind", "{\"blocks\": {\n\"audio\": \"skip\"}}", ":2: blocks.audio: unknown key"},
		{"blocks is not an object", `{"blocks": "skip"}`, ":1: blocks: want an object"},
		{"bad block mode", "{\"blocks\": {\n\"code\": \"hide\"}}", `:2: blocks.code: "hide" is not one of pause, skip`},
		{"color above range", "{\"colors\": {\n\"pivot\": 300}}", ":2: colors.pivot: 300 is out of range: must be from 0 to 255"},
		{"color below range", `{"colors": {"comment": -2}}`, ":1: colors.comment: -2 is out of range: must be from 0 to 255"},
		{"frame above range", `{"colors": {"frame": 256}}`, ":1: colors.frame: 256 is out of range: must be from 0 to 255"},
		{"frame is not the terminal's own", `{"colors": {"frame": -1}}`, ":1: colors.frame: -1 is out of range: must be from 0 to 255 (-1, the terminal's own color, is only for colors.word)"},
		{"tree numbers above range", `{"colors": {"tree_numbers": 256}}`, ":1: colors.tree_numbers: 256 is out of range: must be from 0 to 255"},
		{"tree number current below range", `{"colors": {"tree_number_current": -1}}`, ":1: colors.tree_number_current: -1 is out of range: must be from 0 to 255 (-1, the terminal's own color, is only for colors.word)"},
		{"-1 only for word", `{"colors": {"pivot": -1}}`, ":1: colors.pivot: -1 is out of range: must be from 0 to 255 (-1, the terminal's own color, is only for colors.word)"},
		{"word above range", `{"colors": {"word": 256}}`, ":1: colors.word: 256 is out of range: must be from -1 to 255"},
		{"word below range", `{"colors": {"word": -2}}`, ":1: colors.word: -2 is out of range: must be from -1 to 255"},
		{"color with a fraction", `{"colors": {"string": 2.5}}`, ":1: colors.string: want a whole number"},
		{"color as text", `{"colors": {"number": "red"}}`, ":1: colors.number: want a whole number"},
		{"unknown color role", `{"colors": {"blue": 4}}`, ":1: colors.blue: unknown key"},
		{"colors is not an object", `{"colors": 5}`, ":1: colors: want an object"},
		{"below range", `{"wpm": 0}`, ":1: wpm: 0 is out of range: must be from 1 to 2000"},
		{"above range", `{"wpm": 5000}`, ":1: wpm: 5000 is out of range: must be from 1 to 2000"},
		{"too small, no top", `{"long_len": 0}`, ":1: long_len: 0 is too small: must be at least 1"},
		{"bad enum", "\n\n{\"preset\": \"huge\"}", `:3: preset: "huge" is not one of bare, quiet`},
		{"duplicate key", "{\"wpm\": 1,\n\"wpm\": 2}", ":2: wpm: key given twice"},
		{"unterminated comment", "{}\n/* never", ":2: comment is never closed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.text), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil {
				t.Fatal("want an error")
			}
			if want := path + tt.want; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error %q does not start with %q", err, want)
			}
		})
	}
}

func TestPath(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		home string
		want string
		err  bool
	}{
		{"xdg", map[string]string{"XDG_CONFIG_HOME": "/x"}, "/h", "/x/osmo/config.json", false},
		{"xdg relative is ignored", map[string]string{"XDG_CONFIG_HOME": "rel"}, "/h", "/h/.config/osmo/config.json", false},
		{"xdg empty", map[string]string{"XDG_CONFIG_HOME": ""}, "/h", "/h/.config/osmo/config.json", false},
		{"home only", nil, "/home/u", "/home/u/.config/osmo/config.json", false},
		{"macOS home keeps .config", nil, "/Users/u", "/Users/u/.config/osmo/config.json", false},
		{"termux home", nil, "/data/data/com.termux/files/home", "/data/data/com.termux/files/home/.config/osmo/config.json", false},
		{"no home", nil, "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Path(func(k string) string { return tt.env[k] }, func() (string, error) { return tt.home, nil })
			if (err != nil) != tt.err {
				t.Fatalf("err %v, want error %v", err, tt.err)
			}
			if filepath.ToSlash(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func ptr(s string) *string { return &s }
