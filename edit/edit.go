// Package edit lets a program hand a draft to the person's own editor and
// get the text back. It knows nothing about the screen beyond starting the
// editor on it, so a host with any UI can use it.
package edit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Placement says where the editor appears when it can be put beside the
// caller (inside tmux). Outside tmux every placement hands the terminal to
// the editor.
type Placement string

const (
	Beside  Placement = "beside"  // a split to the side; the default
	Below   Placement = "below"   // a split underneath
	Window  Placement = "window"  // a new tmux window
	Replace Placement = "replace" // the editor takes this pane, never a split
)

// ParsePlacement reads a placement name. The empty string is Beside.
func ParsePlacement(s string) (Placement, error) {
	switch p := Placement(s); p {
	case "":
		return Beside, nil
	case Beside, Below, Window, Replace:
		return p, nil
	}
	return "", fmt.Errorf("unknown placement %q: want beside, below, window or replace", s)
}

// Request describes one editing session. The zero value of every field but
// Text and Path has a working default.
type Request struct {
	Text      string // the initial draft
	Path      string // edit this file in place instead of a draft; Text and Context must be empty
	Context   string // shown above the draft as comment lines, removed from the result
	Comment   string // comment prefix; default from the extension, else "# "
	Ext       string // extension of the draft file, which the editor uses to highlight it; default ".md"
	Placement Placement
	Editor    string // command line of the editor; default $VISUAL, then $EDITOR, then vi
	Title     string // name of the tmux pane or window

	Getenv func(string) string // where the environment comes from; nil is os.Getenv
	Poll   time.Duration       // how often the file is checked for a save; default 200ms

	// OnSave is called with the draft so far each time the editor saves it
	// while it is still open. It runs on its own goroutine, one call at a time.
	OnSave func(Result)

	// Stdin, Stdout and Stderr are what the editor gets when it takes the
	// terminal; nil means the process's own.
	Stdin, Stdout, Stderr *os.File

	Logger *slog.Logger // sizes, positions and durations only, never text; nil is silent
}

// Result is what came back from the editor.
type Result struct {
	Text      string // the draft without the context lines
	Changed   bool   // the text differs from what was offered
	Cancelled bool   // the editor exited non-zero, or the draft was emptied
}

var (
	// ErrNoEditor means no editor command was found to run.
	ErrNoEditor = errors.New("no editor found: set $VISUAL or $EDITOR")
	// ErrContextWithPath means Context was given while editing a file in place.
	ErrContextWithPath = errors.New("context cannot be shown when editing a file in place")
)

// Run opens the editor on the draft and blocks until it closes. Cancelling
// ctx closes the editor and returns ctx's error.
func Run(ctx context.Context, req Request) (Result, error) {
	p, err := Prepare(req)
	if err != nil {
		return Result{}, err
	}
	defer p.Close()
	return p.Run(ctx)
}

func (r Request) getenv(key string) string {
	if r.Getenv == nil {
		return os.Getenv(key)
	}
	return r.Getenv(key)
}

func (r Request) logger() *slog.Logger {
	if r.Logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return r.Logger
}

func (r Request) editor() string {
	if r.Editor != "" {
		return r.Editor
	}
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if v := r.getenv(name); v != "" {
			return v
		}
	}
	return "vi"
}

func (r Request) poll() time.Duration {
	if r.Poll > 0 {
		return r.Poll
	}
	return 200 * time.Millisecond
}

// commentFor is the line comment of the language an extension belongs to.
func commentFor(ext string) string {
	switch strings.ToLower(ext) {
	case ".go", ".c", ".h", ".cpp", ".java", ".js", ".ts", ".rs", ".swift", ".kt":
		return "// "
	case ".sql", ".lua", ".hs":
		return "-- "
	case ".vim":
		return `" `
	}
	return "# "
}

// header is the context as comment lines followed by one blank line.
func header(context, comment string) []string {
	if context == "" {
		return nil
	}
	lines := strings.Split(strings.TrimRight(context, "\n"), "\n")
	for i, l := range lines {
		lines[i] = comment + l
	}
	return append(lines, "")
}

// writeDraft puts the header and text in a fresh file in a private temp
// directory, which the caller removes.
func writeDraft(ext string, head []string, text string) (dir, path string, err error) {
	dir, err = os.MkdirTemp("", "osmo-edit-")
	if err != nil {
		return "", "", fmt.Errorf("create draft directory: %w", err)
	}
	path = filepath.Join(dir, "draft"+ext)
	body := text
	if len(head) > 0 {
		body = strings.Join(head, "\n") + "\n" + text
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		os.RemoveAll(dir)
		return "", "", fmt.Errorf("write draft %s: %w", path, err)
	}
	return dir, path, nil
}

// stripHeader removes the leading lines that are still the header. Matching
// the header itself, not the comment prefix, keeps a draft line that happens
// to start with the prefix.
func stripHeader(content string, head []string) string {
	if len(head) == 0 {
		return content
	}
	lines := strings.SplitAfter(content, "\n")
	n := 0
	for n < len(head) && n < len(lines) && strings.TrimRight(lines[n], " \r\n") == strings.TrimRight(head[n], " ") {
		n++
	}
	return strings.Join(lines[n:], "")
}

func sameText(a, b string) bool {
	return strings.TrimRight(a, "\r\n") == strings.TrimRight(b, "\r\n")
}
