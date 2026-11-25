// Package clip copies text to the clipboard through OSC 52, with fallbacks.
//
// Copy tries, in order: OSC 52 written to the terminal (skipped when output
// is not a terminal, TERM is dumb, or the text is too large), then pbcopy,
// wl-copy and xclip. In Termux, termux-clipboard-set comes first, because it
// is the reliable path there. Copy never alters the bytes it is given.
//
// Under GNU screen (STY set) OSC 52 is written as is: screen needs its own
// passthrough framing, which is not supported, so there Copy leans on the
// native commands. Under tmux the sequence is wrapped (tmux needs
// allow-passthrough on).
//
// OSC 52 size limit: many terminals ignore or truncate payloads above about
// 100 KB, and a second sequence replaces the clipboard rather than appending
// to it, so splitting a large text across sequences would copy only the last
// part. Text whose base64 form exceeds MaxOSC52 is therefore never sent
// through OSC 52: a native command is used if one works, otherwise Copy
// returns ErrTooLarge. Copy cannot tell whether a terminal honored an OSC 52
// sequence; it reports OSC52 once the sequence was written.
package clip

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/tty"
)

// Method names the way a copy was done.
type Method string

const (
	OSC52  Method = "osc52"
	Pbcopy Method = "pbcopy"
	WlCopy Method = "wl-copy"
	Xclip  Method = "xclip"
	Termux Method = "termux-clipboard-set"
)

// MaxOSC52 is the largest base64 payload sent in one OSC 52 sequence.
const MaxOSC52 = 100_000

var (
	// ErrTooLarge: the text is over MaxOSC52 and no native command worked.
	ErrTooLarge = errors.New("clip: text too large for OSC 52 and no clipboard command worked")
	// ErrNoMethod: no method could copy the text.
	ErrNoMethod = errors.New("clip: no clipboard method worked")
)

// Encode returns the OSC 52 sequence that sets the system clipboard to text.
// It returns ErrTooLarge when the payload would exceed MaxOSC52.
func Encode(text string) (string, error) {
	if base64.StdEncoding.EncodedLen(len(text)) > MaxOSC52 {
		return "", ErrTooLarge
	}
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x1b\\", nil
}

// WrapTmux wraps a sequence in tmux's DCS passthrough (it needs
// allow-passthrough on in tmux).
func WrapTmux(seq string) string {
	return "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
}

// Copier holds the environment Copy depends on, so tests can fake it.
type Copier struct {
	Getenv   func(string) string
	LookPath func(string) (string, error)
	// Run starts a command with stdin and waits for it.
	Run func(name string, args []string, stdin string) error
	// Out is the terminal OSC 52 is written to; nil disables OSC 52.
	Out io.Writer
}

// Default returns a Copier for the real environment. OSC 52 is enabled only
// when standard output is a terminal.
func Default() *Copier {
	c := &Copier{
		Getenv:   os.Getenv,
		LookPath: exec.LookPath,
		Run: func(name string, args []string, stdin string) error {
			cmd := exec.Command(name, args...)
			cmd.Stdin = strings.NewReader(stdin)
			return cmd.Run()
		},
	}
	if tty.IsTerminal(os.Stdout) {
		c.Out = os.Stdout
	}
	return c
}

// Copy copies text with the default Copier and reports which method worked.
func Copy(text string) (Method, error) { return Default().Copy(text) }

type command struct {
	m    Method
	args []string
}

var (
	cmdTermux = command{Termux, nil}
	cmdPbcopy = command{Pbcopy, nil}
	cmdWl     = command{WlCopy, nil}
	cmdXclip  = command{Xclip, []string{"-selection", "clipboard"}}
)

// Copy copies text and reports which method worked.
func (c *Copier) Copy(text string) (Method, error) {
	var tooLarge bool
	var errs []error

	tryOSC := func() (Method, bool) {
		if c.Out == nil || c.Getenv("TERM") == "dumb" {
			return "", false
		}
		seq, err := Encode(text)
		if err != nil {
			tooLarge = true
			return "", false
		}
		if c.Getenv("TMUX") != "" {
			seq = WrapTmux(seq)
		}
		if _, err := io.WriteString(c.Out, seq); err != nil {
			errs = append(errs, err)
			return "", false
		}
		return OSC52, true
	}
	tryCmd := func(cmd command) (Method, bool) {
		name := string(cmd.m)
		if _, err := c.LookPath(name); err != nil {
			return "", false
		}
		if err := c.Run(name, cmd.args, text); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			return "", false
		}
		return cmd.m, true
	}

	if c.Getenv("TERMUX_VERSION") != "" {
		if m, ok := tryCmd(cmdTermux); ok {
			return m, nil
		}
	}
	if m, ok := tryOSC(); ok {
		return m, nil
	}
	for _, cmd := range []command{cmdPbcopy, cmdWl, cmdXclip} {
		if m, ok := tryCmd(cmd); ok {
			return m, nil
		}
	}
	base := ErrNoMethod
	if tooLarge {
		base = ErrTooLarge
	}
	return "", errors.Join(append([]error{base}, errs...)...)
}
