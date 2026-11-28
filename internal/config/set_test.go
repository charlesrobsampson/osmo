package config

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestSet(t *testing.T) {
	tests := []struct {
		key, value string
		check      func(Config) bool
		wantErr    string
	}{
		{"wpm", "450", func(c Config) bool { return c.WPM == 450 }, ""},
		{"mode", "page", func(c Config) bool { return c.Mode == "page" }, ""},
		{"layout", "dash", func(c Config) bool { return c.Preset == "dash" }, ""},
		{"preset", "pop", func(c Config) bool { return c.Preset == "pop" }, ""},
		{"colors.pivot", "33", func(c Config) bool { return c.Colors.Pivot == 33 }, ""},
		{"colors.tree_numbers", "33", func(c Config) bool { return c.Colors.TreeNumbers == 33 }, ""},
		{"colors.tree_number_current", "9", func(c Config) bool { return c.Colors.TreeNumberCurrent == 9 }, ""},
		{"colors.word", "-1", func(c Config) bool { return c.Colors.Word == -1 }, ""},
		{"color", "never", func(c Config) bool { return c.Color == "never" }, ""},
		{"comma_mult", "2.5", func(c Config) bool { return c.CommaMult == 2.5 }, ""},
		{"clause_mult", "2.5", func(c Config) bool { return c.ClauseMult == 2.5 }, ""},
		{"long_sentence_words", "60", func(c Config) bool { return c.LongSentenceWords == 60 }, ""},
		{"long_sentence_words", "0", func(c Config) bool { return c.LongSentenceWords == 0 }, ""},
		{"clause_mult", "0.5", nil, "out of range"},
		{"long_sentence_words", "-1", nil, "too small"},
		{"long_sentence_words", "1.5", nil, "want a whole number"},
		{"blocks.table", "skip", func(c Config) bool { return c.BlockTable == "skip" }, ""},
		{"tree_numbers", "relative", func(c Config) bool { return c.TreeNumbers == "relative" }, ""},
		{"tree_numbers", "off", func(c Config) bool { return c.TreeNumbers == "off" }, ""},
		{"tree_numbers", "absolute", nil, `"absolute" is not one of off, relative`},
		{"wpm", "fast", nil, "want a whole number"},
		{"wpm", "0", nil, "out of range"},
		{"wpm", "", nil, "want a whole number"},
		{"mode", "zigzag", nil, `"zigzag" is not one of pivot, ticker, scroll, page`},
		{"layout", "huge", nil, `"huge" is not one of`},
		{"colors.pivot", "300", nil, "out of range"},
		{"colors.pivot", "-1", nil, "-1 is out of range"},
		{"comma_mult", "x", nil, "want a number"},
		{"wmp", "300", nil, `unknown setting "wmp"; did you mean wpm?`},
		{"pivot", "3", nil, "did you mean colors.pivot?"},
		{"nonsense", "1", nil, `unknown setting "nonsense"`},
		{"keys", "x", nil, `unknown setting "keys"`},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			before := Default()
			got, err := Set(before, tt.key, tt.value)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want one containing %q", err, tt.wantErr)
				}
				if got.WPM != before.WPM || got.Mode != before.Mode || got.Preset != before.Preset || got.Colors != before.Colors {
					t.Errorf("a refused value changed the config: %+v", got)
				}
				return
			}
			if err != nil || !tt.check(got) {
				t.Fatalf("Set = %+v, %v", got, err)
			}
			if before.WPM != Default().WPM || before.Mode != Default().Mode || before.Colors != Default().Colors {
				t.Error("Set changed the config it was given")
			}
		})
	}
}

func TestGet(t *testing.T) {
	tests := []struct{ key, want string }{
		{"wpm", "300"}, {"mode", "pivot"}, {"layout", "quiet"}, {"colors.word", "-1"},
		{"comma_mult", "1.5"}, {"blocks.code", "pause"},
	}
	for _, tt := range tests {
		got, err := Get(Default(), tt.key)
		if err != nil || got != tt.want {
			t.Errorf("Get(%q) = %q, %v; want %q", tt.key, got, err, tt.want)
		}
	}
	if _, err := Get(Default(), "wmp"); err == nil || !strings.Contains(err.Error(), "did you mean wpm?") {
		t.Errorf("unknown name: %v", err)
	}
}

func TestNamesAreAllSettable(t *testing.T) {
	for _, name := range Names() {
		v, err := Get(Default(), name)
		if err != nil {
			t.Errorf("Get(%q): %v", name, err)
			continue
		}
		if _, err := Set(Default(), name, v); err != nil {
			t.Errorf("Set(%q, %q): %v", name, v, err)
		}
	}
}

func TestSetReadsBackWhatItStored(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		key := rapid.SampledFrom(Names()).Draw(t, "key")
		value := rapid.OneOf(
			rapid.StringMatching(`-?[0-9]{1,4}(\.[0-9])?`),
			rapid.SampledFrom([]string{"pivot", "page", "dash", "never", "skip", "split", "none", "x"}),
			rapid.String(),
		).Draw(t, "value")
		before := Default()
		got, err := Set(before, key, value)
		if err != nil {
			if got.WPM != before.WPM || got.Mode != before.Mode || got.Preset != before.Preset || got.Colors != before.Colors {
				t.Fatalf("a refused Set(%q, %q) changed the config", key, value)
			}
			return
		}
		again, err := Get(got, key)
		if err != nil {
			t.Fatal(err)
		}
		if round, err := Set(Default(), key, again); err != nil {
			t.Fatalf("what Get gave for %q is refused: %q: %v", key, again, err)
		} else if back, _ := Get(round, key); back != again {
			t.Fatalf("%q: %q then %q", key, again, back)
		}
	})
}

func TestTreeNumbersFile(t *testing.T) {
	for _, tt := range []struct {
		name, src, want, wantErr string
	}{
		{"default is off", `{}`, "off", ""},
		{"relative", `{"tree_numbers": "relative"}`, "relative", ""},
		{"unknown value", `{"tree_numbers": "absolute"}`, "", "tree_numbers"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.src))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want one naming %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || cfg.TreeNumbers != tt.want {
				t.Fatalf("TreeNumbers = %q, %v, want %q", cfg.TreeNumbers, err, tt.want)
			}
			if got, _ := Get(cfg, "tree_numbers"); got != tt.want {
				t.Errorf("Get = %q, want %q", got, tt.want)
			}
		})
	}
}
