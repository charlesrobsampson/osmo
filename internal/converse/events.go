package converse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// event is a line of the agent's stream-json output, with the fields that are
// read; the shape is written down in docs/stream-json.md.
type event struct {
	Type            string  `json:"type"`
	Subtype         string  `json:"subtype"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	Event           struct {
		Type  string `json:"type"`
		Delta struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"delta"`
	} `json:"event"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	SessionID             string   `json:"session_id"`
	Model                 string   `json:"model"`
	PermissionMode        string   `json:"permissionMode"`
	SlashCommands         []string `json:"slash_commands"`
	Skills                []string `json:"skills"`
	Tools                 []string `json:"tools"`
	TerminalSlashCommands []string `json:"terminal_slash_commands"`
	Response              struct {
		Subtype   string `json:"subtype"`
		RequestID string `json:"request_id"`
		Error     string `json:"error"`
		// Body is what the agent says it did: the model's full name, the mode.
		Body struct {
			Mode  string `json:"mode"`
			Model string `json:"model"`
		} `json:"response"`
	} `json:"response"`
	RequestID string `json:"request_id"`
	Request   struct {
		Subtype   string          `json:"subtype"`
		ToolName  string          `json:"tool_name"`
		ToolUseID string          `json:"tool_use_id"`
		Input     json.RawMessage `json:"input"`
		// Suggestions are kept raw: they go back untouched when chosen.
		Suggestions []json.RawMessage `json:"permission_suggestions"`
	} `json:"request"`
	IsError           bool    `json:"is_error"`
	DurationMS        float64 `json:"duration_ms"`
	TotalCostUSD      float64 `json:"total_cost_usd"`
	StopReason        string  `json:"stop_reason"`
	Result            string  `json:"result"`
	PermissionDenials []struct {
		ToolName  string          `json:"tool_name"`
		ToolUseID string          `json:"tool_use_id"`
		ToolInput json.RawMessage `json:"tool_input"`
	} `json:"permission_denials"`
}

// block is one part of a message: text, thinking, a tool call or its result.
type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
	ToolUseID string          `json:"tool_use_id"`
}

// blocks reads a message's content, which is a plain string in a message that
// was sent to the agent and a list of blocks otherwise.
func blocks(content json.RawMessage) []block {
	var list []block
	if json.Unmarshal(content, &list) != nil {
		return nil
	}
	return list
}

// resultText is the text of a tool result, whose content is a string or a list
// of text blocks.
func resultText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var parts []block
	if json.Unmarshal(content, &parts) != nil {
		return string(content)
	}
	var texts []string
	for _, p := range parts {
		texts = append(texts, p.Text)
	}
	return strings.Join(texts, "\n")
}

// summaryFields are the fields of a tool's input that say best what the call
// does, in the order they are looked for.
var summaryFields = []string{"command", "file_path", "path", "pattern", "url", "query", "description", "prompt"}

// summary is the one line that stands for a tool call: its name and the main
// field of its input.
func summary(tool string, input json.RawMessage) string {
	var fields map[string]any
	_ = json.Unmarshal(input, &fields)
	for _, name := range summaryFields {
		if v, ok := fields[name].(string); ok && strings.TrimSpace(v) != "" {
			return "`" + tool + "` " + truncate(strings.ReplaceAll(strings.Join(strings.Fields(v), " "), "`", "'"), 100)
		}
	}
	return "`" + tool + "`"
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}

func indent(raw json.RawMessage) string {
	var b bytes.Buffer
	if json.Indent(&b, raw, "", "  ") != nil {
		return string(raw)
	}
	return b.String()
}

func footer(e event) string {
	end := e.StopReason
	switch {
	case e.IsError:
		end = "error"
	case end == "":
		end = e.Subtype
	}
	if end == "" {
		end = "ended"
	}
	d := time.Duration(e.DurationMS * float64(time.Millisecond)).Round(100 * time.Millisecond)
	line := fmt.Sprintf("%s · %s · $%.4f", end, d, e.TotalCostUSD)
	if e.IsError && e.Result != "" {
		line += "\n" + e.Result
	}
	return line
}
