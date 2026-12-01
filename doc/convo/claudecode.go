package convo

import (
	"encoding/json"
	"regexp"
	"strings"
)

// claudeInjectedTags wrap text that Claude Code puts into user messages and the
// person did not write.
var claudeInjectedTags = []string{
	"system-reminder", "local-command-caveat", "local-command-stdout", "local-command-stderr",
	"command-name", "command-message", "command-args", "user-prompt-submit-hook",
	"ide_opened_file", "ide_selection",
}

// claudeRecordTypes are the "type" values of Claude Code's session lines.
var claudeRecordTypes = map[string]bool{
	"user": true, "assistant": true, "summary": true, "system": true,
	"file-history-snapshot": true, "queue-operation": true, "attachment": true, "progress": true,
}

// claudeInputKeys are the fields of a tool's input worth showing, in order: the
// whole input is often a file's worth of text.
var claudeInputKeys = []string{"command", "file_path", "path", "pattern", "url", "query", "description", "prompt"}

type claudeItem struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Thinking string          `json:"thinking"`
	Name     string          `json:"name"`
	Input    json.RawMessage `json:"input"`
	Content  json.RawMessage `json:"content"`
}

// ClaudeCode reads Claude Code's session files: JSON lines under
// ~/.claude/projects. User and assistant text are turns; tool calls, tool results
// and thinking are parts of the assistant turn they belong to. Text Claude Code
// injects into user messages, side-chain (sub-agent) records and lines of other
// kinds are not read; the latter are counted as skipped.
func ClaudeCode() Adapter {
	injected := regexp.MustCompile(`(?s)<(?:` + strings.Join(claudeInjectedTags, "|") + `)(?:\s[^>]*)?>.*?</(?:` + strings.Join(claudeInjectedTags, "|") + `)>`)
	return Adapter{
		Name: "claude-code",
		Detect: func(first string) bool {
			var head struct {
				Type      string `json:"type"`
				SessionID string `json:"sessionId"`
				UUID      string `json:"uuid"`
				LeafUUID  string `json:"leafUuid"`  // a summary line
				MessageID string `json:"messageId"` // a file history snapshot
			}
			return json.Unmarshal([]byte(first), &head) == nil && claudeRecordTypes[head.Type] &&
				head.SessionID+head.UUID+head.LeafUUID+head.MessageID != ""
		},
		Record: func(line []byte) (Record, error) {
			var r struct {
				Type        string          `json:"type"`
				UUID        string          `json:"uuid"`
				IsMeta      bool            `json:"isMeta"`
				IsSidechain bool            `json:"isSidechain"`
				Timestamp   json.RawMessage `json:"timestamp"`
				Message     struct {
					ID      string          `json:"id"`
					Model   string          `json:"model"`
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			}
			if err := json.Unmarshal(line, &r); err != nil {
				return Record{}, &RecordError{"not a JSON object with a string type"}
			}
			switch {
			case r.Type != "user" && r.Type != "assistant", r.IsSidechain:
				return Record{}, ErrSkip
			case r.IsMeta:
				return Record{}, nil
			}

			var items []claudeItem
			var whole string
			if json.Unmarshal(r.Message.Content, &whole) == nil {
				items = append(items, claudeItem{Type: "text", Text: whole})
			} else if err := json.Unmarshal(r.Message.Content, &items); err != nil {
				return Record{}, &RecordError{"message content is neither text nor a list of items"}
			}

			var parts []Part
			hasText := false
			for _, it := range items {
				switch it.Type {
				case "text":
					text := strings.TrimSpace(injected.ReplaceAllString(it.Text, ""))
					if r.Type == "assistant" {
						text = strings.TrimSpace(it.Text)
					}
					if text != "" {
						parts = append(parts, Part{Kind: PartText, Text: text})
						hasText = true
					}
				case "thinking":
					if strings.TrimSpace(it.Thinking) != "" {
						parts = append(parts, Part{Kind: PartThinking, Text: it.Thinking})
					}
				case "tool_use":
					parts = append(parts, Part{Kind: PartToolCall, Name: it.Name, Text: claudeInputSummary(it.Input)})
				case "tool_result":
					parts = append(parts, Part{Kind: PartToolResult, Text: claudeResultText(it.Content)})
				}
			}

			rec := Record{ID: r.UUID, Parts: parts, Time: timeOf(r.Timestamp)}
			switch {
			case r.Type == "assistant":
				rec.Role = "agent"
				if strings.HasPrefix(r.Message.Model, "claude-") {
					rec.Name = "claude"
				}
				if r.Message.ID != "" {
					rec.ID = r.Message.ID
				}
			case hasText || len(parts) == 0:
				rec.Role = "user"
			}
			return rec, nil
		},
	}
}

// claudeInputSummary is the main field of a tool call's input as inline code.
func claudeInputSummary(input json.RawMessage) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(input, &fields) != nil {
		return ""
	}
	for _, key := range claudeInputKeys {
		var s string
		if json.Unmarshal(fields[key], &s) == nil && strings.TrimSpace(s) != "" {
			s = strings.Join(strings.Fields(s), " ")
			fence := "`"
			for strings.Contains(s, fence) {
				fence += "`"
			}
			return fence + " " + s + " " + fence
		}
	}
	return ""
}

// claudeResultText is a tool result's content, which is text or a list of items
// of which only the text ones are read.
func claudeResultText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var items []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	var texts []string
	if json.Unmarshal(content, &items) == nil {
		for _, it := range items {
			if it.Type == "text" {
				texts = append(texts, it.Text)
			}
		}
	}
	return strings.Join(texts, "\n\n")
}
