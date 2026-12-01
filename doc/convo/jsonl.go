package convo

import (
	"encoding/json"
	"strings"
)

type jsonTurn struct {
	Timestamp     json.RawMessage `json:"timestamp"`
	Role          *string         `json:"role"`
	Text          *string         `json:"text"`
	NeedsDecision *bool           `json:"needs_decision"`
	ID            string          `json:"id"`
	Name          string          `json:"name"`
}

// readJSONLines reads one turn per non-blank line. Reasons are fixed strings: a
// decoder error can quote the line.
func readJSONLines(lines []string) ([]rawTurn, []Problem) {
	var turns []rawTurn
	var problems []Problem
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var jt jsonTurn
		reason := ""
		switch err := json.Unmarshal([]byte(line), &jt); {
		case err != nil:
			reason = "not a JSON object with string role and text, bool needs_decision, string id and string name"
		case jt.Role == nil || strings.TrimSpace(*jt.Role) == "":
			reason = "role is missing or empty"
		case jt.Text == nil:
			reason = "text is missing"
		}
		if reason != "" {
			problems = append(problems, Problem{Line: i + 1, Reason: reason})
			continue
		}
		turns = append(turns, rawTurn{role: strings.TrimSpace(*jt.Role), id: jt.ID, name: jt.Name, needsDecision: jt.NeedsDecision != nil && *jt.NeedsDecision, declined: jt.NeedsDecision != nil && !*jt.NeedsDecision, text: *jt.Text, time: timeOf(jt.Timestamp)})
	}
	return turns, problems
}
