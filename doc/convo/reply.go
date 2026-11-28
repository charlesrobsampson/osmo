package convo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrReadOnly means the file is an agent's own transcript, which only that
	// tool writes to.
	ErrReadOnly = errors.New("it is a coding agent's own session file, which only that tool writes")
	// ErrEmptyReply means the reply has no text.
	ErrEmptyReply = errors.New("reply is empty")
	// ErrBadRole means the role is empty, or has a space in a file of turn markers.
	ErrBadRole = errors.New("reply role is empty or has a space")
)

// Reply is a turn to add to the end of a conversation file.
type Reply struct {
	Role string
	Text string
}

// AppendReply adds r as a new turn at the end of the conversation in path, in the
// form the file is in (o.Format, or what Auto makes of it), with the next id for
// the role: its first letter, lowercased, and the number after the highest one the
// file has. The file must exist. It is never rewritten: the turn goes out in one
// write to a file opened for appending, so a reader sees it whole or not at all.
// o.Adapters and o.Adapter are only used to refuse the transcript of a tool.
func AppendReply(path string, o Options, r Reply) (id string, err error) {
	role, text := strings.TrimSpace(r.Role), strings.TrimRight(r.Text, " \t\r\n")
	switch {
	case strings.TrimSpace(text) == "":
		return "", ErrEmptyReply
	case role == "":
		return "", ErrBadRole
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return "", fmt.Errorf("reply to %s: %w", path, err)
	}
	defer f.Close()
	raw, lines, err := readLines(f, o)
	if err != nil {
		return "", fmt.Errorf("reply to %s: %w", path, err)
	}
	format := o.Format
	if format == Auto {
		format = autoFormat(lines)
	}
	var turns []rawTurn
	if format == JSONL {
		turns, _ = readJSONLines(lines)
	} else {
		turns, _ = readMarkedText(lines)
	}
	id = nextID(turns, role)

	var out bytes.Buffer
	if format == JSONL {
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			out.WriteByte('\n')
		}
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(struct {
			Role string `json:"role"`
			ID   string `json:"id"`
			Text string `json:"text"`
		}{role, id, text}); err != nil {
			return "", fmt.Errorf("reply to %s: encode: %w", path, err)
		}
	} else {
		if strings.ContainsFunc(role, unicode.IsSpace) {
			return "", fmt.Errorf("reply to %s: %w", path, ErrBadRole)
		}
		// A blank line sets the turn apart from the one before it.
		switch {
		case len(raw) == 0:
		case bytes.HasSuffix(raw, []byte("\n\n")):
		case raw[len(raw)-1] == '\n':
			out.WriteByte('\n')
		default:
			out.WriteString("\n\n")
		}
		fmt.Fprintf(&out, "%s%s id=%s%s\n", markerOpen, role, id, markerClose)
		for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
			// A leading space is what makes a marker-looking line ordinary text.
			if _, isMarker := markerFields(line); isMarker {
				out.WriteByte(' ')
			}
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	switch n, err := f.Write(out.Bytes()); {
	case err != nil:
		return "", fmt.Errorf("reply to %s: write: %w", path, err)
	case n < out.Len():
		return "", fmt.Errorf("reply to %s: write: %w", path, io.ErrShortWrite)
	}
	return id, nil
}

// CanReply says whether AppendReply would take a reply for the conversation in path:
// the error is the one it would give for the file itself (ErrReadOnly for a tool's
// transcript), so a person is told before writing, not after.
func CanReply(path string, o Options) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("reply to %s: %w", path, err)
	}
	defer f.Close()
	// Only the first non-blank line says whose transcript it is, so a long file is not read.
	var first []string
	in := bufio.NewReader(f)
	for len(first) == 0 {
		line, err := in.ReadString('\n')
		if strings.TrimSpace(line) != "" {
			first = append(first, line)
		}
		if err != nil {
			break
		}
	}
	return checkWritable(first, o, path)
}

// readLines reads the conversation as bytes and as the lines Parse sees, and refuses
// the transcript of a tool.
func readLines(r io.Reader, o Options) (raw []byte, lines []string, err error) {
	raw, err = io.ReadAll(io.LimitReader(r, MaxInput+1))
	switch {
	case err != nil:
		return nil, nil, fmt.Errorf("read: %w", err)
	case len(raw) > MaxInput:
		return nil, nil, fmt.Errorf("%w (limit %d bytes)", ErrTooLarge, MaxInput)
	}
	s := strings.ToValidUTF8(string(raw), "�")
	lines = strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n")
	if err := checkWritable(lines, o, ""); err != nil {
		return nil, nil, err
	}
	return raw, lines, nil
}

// checkWritable refuses the transcript of a tool, found by its first non-blank line or
// named in o.
func checkWritable(lines []string, o Options, path string) error {
	fl, err := NewFollowerWith(o)
	if err != nil {
		return err
	}
	if fl.forced != nil || fl.detect(lines) != nil {
		if path != "" {
			return fmt.Errorf("reply to %s: %w", path, ErrReadOnly)
		}
		return ErrReadOnly
	}
	return nil
}

// nextID is the role's initial and the number after the highest number of that
// initial among the ids of turns, and one no turn has.
func nextID(turns []rawTurn, role string) string {
	first, _ := utf8.DecodeRuneInString(role)
	initial := string(unicode.ToLower(first))
	used := make(map[string]bool, len(turns))
	highest := 0
	for _, t := range turns {
		used[t.id] = true
		if digits, ok := strings.CutPrefix(t.id, initial); ok && digits != "" && strings.Trim(digits, "0123456789") == "" {
			if n, err := strconv.Atoi(digits); err == nil {
				highest = max(highest, n)
			}
		}
	}
	for n := highest + 1; ; n++ {
		if id := initial + strconv.Itoa(n); !used[id] {
			return id
		}
	}
}
