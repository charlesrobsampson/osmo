package main

import (
	"fmt"
	"io"
	"strings"
)

// runColors prints the 256 colors with their numbers, then the colors in use.
// Without color it prints the same numbers as plain text.
func runColors(args []string, stdout, stderr io.Writer, env environment) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "osmo: want: osmo colors")
		usage(stderr)
		return 2
	}
	cfg, err := loadConfig(env)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1
	}
	color, _ := screenCaps(cfg, env.getenv)
	var b strings.Builder
	for n := 0; n < 256; n++ {
		if !color {
			fmt.Fprintf(&b, "%4d", n)
		} else {
			// The number is drawn in white or black, whichever reads on the
			// cell: by brightness for the 6x6x6 cube and the grays, by list
			// for the sixteen the terminal sets itself.
			whiteText := n == 0 || n == 1 || n == 4 || n == 5 || n == 8
			if c := n - 16; c >= 0 && c < 216 {
				brightness := 0
				for i, step := range [3]int{c / 36, c / 6 % 6, c % 6} {
					if step > 0 {
						brightness += [3]int{299, 587, 114}[i] * (55 + 40*step)
					}
				}
				whiteText = brightness < 128*1000
			} else if n >= 232 {
				whiteText = n < 244
			}
			text := 30
			if whiteText {
				text = 97
			}
			fmt.Fprintf(&b, "\x1b[%d;48;5;%dm%4d\x1b[0m", text, n, n)
		}
		if n%16 == 15 {
			b.WriteString("\n")
		}
	}
	b.WriteString("\nin use:\n")
	for _, role := range cfg.Colors.Roles() {
		switch {
		case role.Number < 0:
			fmt.Fprintf(&b, "%s %d (the terminal's own color)\n", role.Name, role.Number)
		case color:
			fmt.Fprintf(&b, "\x1b[38;5;%dm%s\x1b[0m %d\n", role.Number, role.Name, role.Number)
		default:
			fmt.Fprintf(&b, "%s %d\n", role.Name, role.Number)
		}
	}
	fmt.Fprint(stdout, b.String())
	return 0
}
