package tui

import (
	"errors"
	"strings"
)

// parseCommandLine splits what was typed after ":" into the command and its
// words. Words are cut at spaces; single or double quotes keep spaces in a
// word and are dropped, and a backslash inside double quotes escapes a quote
// or a backslash. A pair of quotes alone is an empty word.
func parseCommandLine(line string) (name string, args []string, err error) {
	var words []string
	var word strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range strings.TrimLeft(line, " :") {
		switch {
		case escaped:
			if r != '"' && r != '\\' {
				word.WriteRune('\\')
			}
			word.WriteRune(r)
			escaped = false
		case quote == '"' && r == '\\':
			escaped = true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 || escaped {
		return "", nil, errors.New("unterminated quote")
	}
	if inWord {
		words = append(words, word.String())
	}
	if len(words) == 0 {
		return "", nil, nil
	}
	return words[0], words[1:], nil
}

// setItem is one word group of :set. A key alone or followed by ? asks for the
// value; assign says the value was given.
type setItem struct {
	key, value string
	assign     bool
}

// parseSetArgs reads the words after :set: key=value, key value, key? or key.
func parseSetArgs(args []string) ([]setItem, error) {
	if len(args) == 0 {
		return nil, errors.New("set what? Try :set wpm=400, or :set wpm? to see a value")
	}
	var items []setItem
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if key, value, ok := strings.Cut(arg, "="); ok {
			if key == "" {
				return nil, errors.New("no setting name before =")
			}
			items = append(items, setItem{key, value, true})
			continue
		}
		key := strings.TrimSuffix(arg, "?")
		if key == "" {
			return nil, errors.New("no setting name before ?")
		}
		if key == arg && i+1 < len(args) && !strings.Contains(args[i+1], "=") && !strings.HasSuffix(args[i+1], "?") {
			items = append(items, setItem{key, args[i+1], true})
			i++
			continue
		}
		items = append(items, setItem{key: key})
	}
	return items, nil
}
