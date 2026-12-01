package convo

import "strings"

const (
	markerOpen  = "=== "
	markerClose = " ==="
	defaultRole = "text"
)

// readMarkedText splits lines at marker lines. Text before the first marker is a
// turn with the default role, so a pasted log reads as one section.
func readMarkedText(lines []string) ([]rawTurn, []Problem) {
	var turns []rawTurn
	var problems []Problem
	var body []string
	current := rawTurn{role: defaultRole}
	implicit := true

	closeTurn := func() {
		current.text = strings.Join(body, "\n")
		if !implicit || strings.TrimSpace(current.text) != "" {
			turns = append(turns, current)
		}
		body = body[:0]
	}
	for i, line := range lines {
		fields, isMarker := markerFields(line)
		if !isMarker {
			body = append(body, line)
			continue
		}
		next := rawTurn{role: fields[0], line: i}
		valid := true
		for _, attr := range fields[1:] {
			name, hasName := strings.CutPrefix(attr, "name=")
			switch id, hasID := strings.CutPrefix(attr, "id="); {
			case attr == "decision":
				next.needsDecision = true
			case hasID && id != "":
				next.id = id
			case hasName && name != "":
				next.name = name
			case hasTime(attr):
				next.time = parseTime(attr[strings.IndexByte(attr, '=')+1:])
			default:
				valid = false
			}
		}
		if !valid {
			problems = append(problems, Problem{Line: i + 1, Reason: "marker has an attribute other than id=value, name=value, time=value, date=value or decision; read as text"})
			body = append(body, line)
			continue
		}
		closeTurn()
		current, implicit = next, false
	}
	closeTurn()
	return turns, problems
}

// markerFields is what is between the === of a line that looks like a turn marker, split
// at spaces. A line that has nothing there is ordinary text.
func markerFields(line string) ([]string, bool) {
	marker := strings.TrimRight(line, " \t")
	if !strings.HasPrefix(marker, markerOpen) || !strings.HasSuffix(marker, markerClose) || len(marker) < len(markerOpen)+len(markerClose) {
		return nil, false
	}
	fields := strings.Fields(marker[len(markerOpen) : len(marker)-len(markerClose)])
	return fields, len(fields) > 0
}
