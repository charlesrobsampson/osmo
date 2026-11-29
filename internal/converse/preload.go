package converse

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// maxPreload is the longest conversation file that is shown before the agent
// speaks, the same limit as for a followed file.
const maxPreload = 64 << 20

// Preload reads a conversation file, plain text or JSON lines, as the plain
// text form that NewStreamJSON shows before the agent speaks.
func Preload(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxPreload+1))
	if err != nil {
		return "", fmt.Errorf("read conversation: %w", err)
	}
	if len(data) > maxPreload {
		return "", errors.New("conversation is longer than 64 MiB")
	}
	text := string(data)
	if !strings.HasPrefix(strings.TrimSpace(text), "{") {
		return strings.TrimRight(text, "\n") + "\n", nil
	}
	var out strings.Builder
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(nil, maxPreload)
	for n := 1; sc.Scan(); n++ {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var turn struct {
			Role *string `json:"role"`
			Text *string `json:"text"`
			ID   string  `json:"id"`
			Name string  `json:"name"`
		}
		if err := json.Unmarshal(sc.Bytes(), &turn); err != nil || turn.Role == nil || turn.Text == nil {
			return "", fmt.Errorf("conversation line %d is not a turn", n)
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		marker := "=== " + strings.Join(strings.Fields(*turn.Role), "-")
		if turn.ID != "" && !strings.ContainsAny(turn.ID, " \t") {
			marker += " id=" + turn.ID
		}
		if name := strings.Join(strings.Fields(turn.Name), ""); name != "" && name == strings.TrimSpace(turn.Name) {
			marker += " name=" + name
		}
		out.WriteString(marker + " ===\n")
		for _, line := range strings.Split(strings.TrimRight(*turn.Text, "\n"), "\n") {
			out.WriteString(textLine(line) + "\n")
		}
	}
	return out.String(), sc.Err()
}
