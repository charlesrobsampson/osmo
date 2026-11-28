package config

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestFollowPatterns(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		want    []string
		errLine int    // 1-based, 0 for no error
		errKey  string // the key the error names
		errText string
	}{
		{"no section is the defaults", `{}`, defaultFollowPatterns, 0, "", ""},
		{"own patterns replace the defaults", `{"follow": {"patterns": ["ok\\?", "(?i)maybe"]}}`, []string{`ok\?`, `(?i)maybe`}, 0, "", ""},
		{"an empty list switches the guess off", `{"follow": {"patterns": []}}`, []string{}, 0, "", ""},
		{"a section without patterns keeps the defaults", `{"follow": {}}`, defaultFollowPatterns, 0, "", ""},
		{"bad pattern", "{\n  \"follow\": {\n    \"patterns\": [\"fine\", \"(open\"]\n  }\n}", nil, 3, "follow.patterns", "pattern 2"},
		{"not a list", `{"follow": {"patterns": "x"}}`, nil, 1, "follow.patterns", "want a list"},
		{"not text", `{"follow": {"patterns": [3]}}`, nil, 1, "follow.patterns", "want a list"},
		{"not an object", `{"follow": []}`, nil, 1, "follow", "want an object"},
		{"unknown key", `{"follow": {"words": []}}`, nil, 1, "follow.words", "unknown key"},
		{"given twice", `{"follow": {"patterns": [], "patterns": []}}`, nil, 1, "follow.patterns", "given twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.file))
			if tt.errLine != 0 {
				e, ok := err.(*Error)
				if !ok || e.Line != tt.errLine || e.Key != tt.errKey || !strings.Contains(e.Msg, tt.errText) {
					t.Fatalf("error %#v, want line %d key %s containing %q", err, tt.errLine, tt.errKey, tt.errText)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.FollowPatterns(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("patterns %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDefaultFollowPatternsCompileAndMatch(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{"Shall I delete it?", true},
		{"All done.", false},
		{"Which one do you prefer", true},
		{"Do you want me to continue", true},
		{"Let me know when ready.", true},
		{"What is next?  \n", true},
		{"I removed the cache.", false},
	}
	var res []*regexp.Regexp
	for _, p := range Default().FollowPatterns() {
		res = append(res, regexp.MustCompile(p))
	}
	for _, tt := range tests {
		got := false
		for _, re := range res {
			got = got || re.MatchString(tt.text)
		}
		if got != tt.want {
			t.Errorf("%q matches %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestAnyLiteralPatternsLoad(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		words := rapid.SliceOf(rapid.StringMatching(`[ -~]{1,12}`)).Draw(t, "words")
		list := make([]string, len(words))
		var b strings.Builder
		b.WriteString(`{"follow":{"patterns":[`)
		for i, w := range words {
			list[i] = regexp.QuoteMeta(w)
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(strconv.Quote(list[i]))
		}
		b.WriteString(`]}}`)
		cfg, err := Parse([]byte(b.String()))
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.FollowPatterns(); len(got) != len(list) || (len(list) > 0 && !reflect.DeepEqual(got, list)) {
			t.Fatalf("got %q, want %q", got, list)
		}
	})
}

func TestSavingLeavesTheFollowSectionAlone(t *testing.T) {
	in := "{\n  \"follow\": { \"patterns\": [\"ok\\\\?\"] }, // mine\n  \"wpm\": 300\n}\n"
	snap := from(t, in, func(c *Config) { c.WPM = 400 })
	got, err := saveText(t, &in, snap, PartAll, "")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(in, "300", "400", 1)
	if got != want {
		t.Fatalf("saved\n%s\nwant\n%s", got, want)
	}
}

func TestSavingFollowShowKeepsThePatternsNextToIt(t *testing.T) {
	in := "{\n  \"follow\": { \"patterns\": [\"ok\\\\?\"] }\n}\n"
	snap := from(t, in, func(c *Config) { c.FollowShow = "all" })
	got, err := saveText(t, &in, snap, PartAll, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse([]byte(got))
	if err != nil || cfg.FollowShow != "all" || !reflect.DeepEqual(cfg.FollowPatterns(), []string{`ok\?`}) {
		t.Fatalf("saved\n%s\nreloads as show %q, patterns %q, err %v", got, cfg.FollowShow, cfg.FollowPatterns(), err)
	}
}
