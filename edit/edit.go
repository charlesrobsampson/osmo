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
	"os/exec"
	"path/filepath"
	"slices"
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
	// NoFallback makes an unset $VISUAL and $EDITOR an error (ErrNoEditor)
	// instead of starting vi, for a host that would rather tell the person than
	// open an editor they did not choose.
	NoFallback bool
	Title      string // name of the tmux pane or window

	Getenv func(string) string // where the environment comes from; nil is os.Getenv
	Poll   time.Duration       // how often the file is checked for a save; default 200ms

	// OnSave is called with the draft so far when the editor has saved it
	// while it is still open, once the file has stopped changing (about two
	// Poll intervals), so a save made just before the editor exits may only
	// show in the Result. A save with the same text as the last one reported
	// is not reported again, and an empty draft is never reported. It runs on its own goroutine, one call at a time.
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
	// ErrEditorDetaches means the editor is a window-based one that returns at
	// once unless told to wait, so the draft would be read before it is written.
	ErrEditorDetaches = errors.New("editor returns before the draft is written")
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
	if r.NoFallback {
		return ""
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

// problem is an error whose text says what is wrong and what to do, and that
// is also one of the package's errors.
type problem struct {
	msg  string
	kind error
}

func (p *problem) Error() string { return p.msg }
func (p *problem) Unwrap() error { return p.kind }

// detaching names the editors that start a window and return at once, with the
// flag that makes each wait. All of them take -w.
var detaching = map[string]bool{"code": true, "code-insiders": true, "codium": true, "cursor": true, "windsurf": true, "subl": true, "mate": true, "zed": true, "gedit": true}

// checkEditor says whether the editor command line can run here, before
// anything is written: it is set, it is on PATH, and it waits for the draft.
func checkEditor(editor string) error {
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		return ErrNoEditor
	}
	if _, err := exec.LookPath(fields[0]); err != nil {
		return &problem{fmt.Sprintf("editor %q is not on PATH: set $VISUAL or $EDITOR to one that is", fields[0]), ErrNoEditor}
	}
	name := filepath.Base(fields[0])
	if detaching[name] && !slices.ContainsFunc(fields[1:], func(f string) bool { return f == "-w" || f == "--wait" }) {
		return &problem{fmt.Sprintf("editor %q returns before you have written anything: set $VISUAL to %q", name, name+" --wait"), ErrEditorDetaches}
	}
	return nil
}
