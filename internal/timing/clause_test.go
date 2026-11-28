package timing

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func words(n int, every int, mark string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString("word")
		if every > 0 && i%every == 0 && i < n {
			b.WriteString(mark)
		}
		b.WriteString(" ")
	}
	return strings.TrimSpace(b.String()) + "."
}

func delaysOf(t testing.TB, text string, cfg Config) []time.Duration {
	t.Helper()
	d := mustParse(t, text)
	e := New(d, cfg, NewAutoClock())
	out := make([]time.Duration, d.WordCount())
	for i := range out {
		out[i] = e.Delay(i)
	}
	return out
}

func TestClausePause(t *testing.T) {
	cases := []struct {
		name string
		text string
		pos  int
		mod  func(*Config)
		want time.Duration
	}{
		{"semicolon", "one; two", 0, nil, secs(1.75)},
		{"colon", "one: two", 0, nil, secs(1.75)},
		{"semicolon in closing quote", "\"one;\" two", 0, nil, secs(1.75)},
		{"separator token", "J53 · Session spend", 1, nil, secs(1.75)},
		{"separator inside a word", "J53·Spend now", 0, nil, secs(1)},
		{"separator inside a word, next", "a·b c", 0, nil, secs(1)},
		{"custom multiplier", "one; two", 0, func(c *Config) { c.ClauseMult = 2.5 }, secs(2.5)},
		{"off keeps the comma pause on semicolon", "one; two", 0, func(c *Config) { c.ClauseMult = 1 }, secs(1.5)},
		{"off leaves separator alone", "a · b", 1, func(c *Config) { c.ClauseMult = 1 }, secs(1)},
		{"never under a comma", "one; two", 0, func(c *Config) { c.ClauseMult = 1.2; c.CommaMult = 3 }, secs(3)},
		{"sentence end wins", "one: Two.", 0, nil, secs(1.75)},
		{"comma stays", "one, two", 0, nil, secs(1.5)},
		{"time of day is not a clause", "at 12:30 sharp", 1, nil, secs(1)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.WPM = 60
			if c.mod != nil {
				c.mod(&cfg)
			}
			if got := New(mustParse(t, c.text), cfg, NewAutoClock()).Delay(c.pos); got != c.want {
				t.Fatalf("Delay(%d) = %v, want %v", c.pos, got, c.want)
			}
		})
	}
}

func TestRunOnPause(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WPM = 60
	slight := secs(1.375)
	cases := []struct {
		name   string
		text   string
		mod    func(*Config)
		paused []int // word positions with a delay above 1s, other than the last word
	}{
		{"120 words with a semicolon every 15", words(120, 15, ";"), nil, []int{14, 29, 44, 59, 74, 89, 104}},
		{"120 plain words", words(120, 0, ""), nil, []int{24, 49, 74, 99}},
		{"40 words is not long", words(40, 0, ""), nil, nil},
		{"41 words is long", words(41, 0, ""), nil, []int{24}},
		{"off by the limit", words(120, 0, ""), func(c *Config) { c.LongSentenceWords = 0 }, nil},
		{"off by the clause multiplier", words(120, 0, ""), func(c *Config) { c.ClauseMult = 1 }, nil},
		{"comma restarts the count", words(60, 20, ","), nil, []int{19, 39}},
		{"gap over 25 after a comma", "a, " + words(60, 0, ""), nil, []int{0, 25, 50}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := cfg
			if c.mod != nil {
				c.mod(&cfg)
			}
			got := delaysOf(t, c.text, cfg)
			var paused []int
			for i, d := range got[:len(got)-1] {
				if d > time.Second {
					paused = append(paused, i)
				}
			}
			if fmt.Sprint(paused) != fmt.Sprint(c.paused) {
				t.Fatalf("paused words %v, want %v", paused, c.paused)
			}
			if c.name == "120 plain words" {
				for _, i := range c.paused {
					if got[i] != slight {
						t.Fatalf("word %d delay %v, want %v", i, got[i], slight)
					}
				}
			}
		})
	}
}

func TestClauseOffGivesOldDelays(t *testing.T) {
	texts := []string{
		"one; two: three · four, five. Six",
		words(120, 15, ";") + " " + words(90, 0, ""),
		"### J53 · Session spend\n\nitem: a; b; c",
	}
	for _, text := range texts {
		cfg := DefaultConfig()
		cfg.ClauseMult = 1
		old := cfg
		old.LongSentenceWords = 0
		got, want := delaysOf(t, text, cfg), delaysOf(t, text, old)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("clause_mult=1 changed delays for %q", text)
		}
	}
}

func TestPropClauseOnlyAddsTime(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := genText(rapid.IntRange(0, 120)).Draw(t, "text")
		d := mdParse(t, text)
		cfg := genConfig().Draw(t, "cfg")
		cfg.ClauseMult = rapid.Float64Range(0, 5).Draw(t, "clause")
		cfg.LongSentenceWords = rapid.IntRange(0, 60).Draw(t, "limit")
		base := cfg
		base.ClauseMult, base.LongSentenceWords = 1, 0
		on, off := New(d, cfg, NewAutoClock()), New(d, base, NewAutoClock())
		for i := 0; i < d.WordCount(); i++ {
			if on.Delay(i) <= 0 || on.Delay(i) < off.Delay(i) {
				t.Fatalf("word %d: %v with clause pauses, %v without", i, on.Delay(i), off.Delay(i))
			}
		}
		if on.Remaining(0).Time < off.Remaining(0).Time {
			t.Fatal("total time shrank")
		}
	})
}

func BenchmarkRunOnBuild(b *testing.B) {
	d := mustParse(b, words(10000, 0, ""))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		New(d, DefaultConfig(), NewAutoClock())
	}
}
