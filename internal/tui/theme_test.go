package tui

import (
	"fmt"
	"strings"
	"testing"
)

var customTheme = Theme{
	Word: 250, Pivot: 33, Guide: 20, Context: 21, Status: 22, Title: 23,
	Keyword: 100, String: 101, Number: 102, Comment: 103,
}

const themeCode = "```go\nreturn 1 // x\nname := \"abc\"\nfunc main() {}\n```\n"

// themeScreens draws what a reader sees with the theme: each read mode with
// the title and status, then a code block.
func themeScreens(t *testing.T, theme Theme) string {
	var b strings.Builder
	m := titled(t, 40, 10, Options{Title: "essay.md", Color: true, Theme: theme, Preset: "guided"})
	for _, mode := range []string{"pivot", "ticker", "scroll", "page"} {
		fmt.Fprintf(&b, "%s\n", mode)
		for _, l := range screenLines(m) {
			fmt.Fprintf(&b, "|%s|\n", strings.ReplaceAll(l, "\x1b", "ESC"))
		}
		m, _ = send(t, m, press('r'))
	}
	code := key(t, resize(t, newBlockTest(t, themeCode, Options{Color: true, Theme: theme}), 40, 10), space)
	b.WriteString("code\n")
	for _, l := range screenLines(code) {
		fmt.Fprintf(&b, "|%s|\n", strings.ReplaceAll(l, "\x1b", "ESC"))
	}
	return b.String()
}

func TestThemeGolden(t *testing.T) {
	tests := []struct {
		name  string
		theme Theme
	}{
		{"theme_default", DefaultTheme()},
		{"theme_custom", customTheme},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			golden(t, "testdata/"+tt.name+".golden", themeScreens(t, tt.theme))
		})
	}
}

func TestZeroThemeIsTheDefault(t *testing.T) {
	if got, want := themeScreens(t, Theme{}), themeScreens(t, DefaultTheme()); got != want {
		t.Errorf("zero Theme draws differently from DefaultTheme:\n%s\n%s", got, want)
	}
}

func TestThemeColorsReachTheScreen(t *testing.T) {
	got := themeScreens(t, customTheme)
	for name, sgr := range map[string]string{
		"word": "38;5;250", "pivot": "38;5;33", "guide": "38;5;20", "context": "38;5;21",
		"status": "38;5;22", "title": "38;5;23", "keyword": "38;5;100", "string": "38;5;101",
		"number": "38;5;102", "comment": "38;5;103",
	} {
		if !strings.Contains(got, sgr) {
			t.Errorf("%s: no %s on the screens", name, sgr)
		}
	}
}

func TestWordInTheTerminalsOwnColor(t *testing.T) {
	m := titled(t, 40, 10, Options{Color: true, Theme: Theme{Word: -1, Pivot: 33}})
	if got := m.Render(); strings.Contains(got, "38;5;-1") || !strings.Contains(got, "38;5;33") {
		t.Errorf("word -1 should add no color of its own:\n%q", got)
	}
}

func TestThemeNeverColorsPlainText(t *testing.T) {
	if got := themeScreensPlain(t); strings.Contains(got, "\x1b") {
		t.Errorf("escape codes without Color:\n%q", got)
	}
}

func themeScreensPlain(t *testing.T) string {
	m := titled(t, 40, 10, Options{Title: "essay.md", Theme: customTheme})
	code := key(t, resize(t, newBlockTest(t, themeCode, Options{Theme: customTheme}), 40, 10), space)
	return m.Render() + code.Render()
}
