package convo

import (
	"encoding/json"
	"strings"
	"time"
)

// parseTime reads an RFC 3339 time. Anything else is no time rather than a
// problem: a turn is still a turn without one.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil {
		return time.Time{}
	}
	return t
}

// timeOf is parseTime of a JSON string, and no time for any other JSON value.
func timeOf(raw json.RawMessage) time.Time {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return time.Time{}
	}
	return parseTime(s)
}

// hasTime is whether a marker attribute is time=value or date=value with a value.
func hasTime(attr string) bool {
	name, value, ok := strings.Cut(attr, "=")
	return ok && value != "" && (name == "time" || name == "date")
}
