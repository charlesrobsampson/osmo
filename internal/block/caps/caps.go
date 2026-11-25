// Package caps detects what the terminal can display: color depth, kitty
// graphics and key-release events.
//
// DetectEnv guesses from environment variables alone. Probe asks the terminal
// with queries that are safe to send: a terminal that does not understand
// them ignores them, and a DA1 query sent last always gets an answer, so a
// silent terminal is told apart from a slow one. Detect combines the two and
// falls back to the environment alone whenever it cannot probe (not a
// terminal, TERM=dumb, no read deadlines, no stty), which is also the plain
// path in Termux: every capability reads false and the caller uses text.
package caps

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/charlesrobsampson/osmo/internal/keys/hold"
	"github.com/charlesrobsampson/osmo/internal/tty"
)

// Color is the color depth a terminal can show.
type Color int

const (
	ColorNone Color = iota
	Color16
	Color256
	ColorTrue
)

// Caps is what the terminal supports.
type Caps struct {
	Color         Color
	KittyGraphics bool // kitty graphics protocol
	KeyRelease    bool // kitty keyboard protocol with key-release events
	// Probed is true when the terminal answered the queries, so
	// KittyGraphics and KeyRelease are facts rather than guesses.
	Probed bool
}

// DetectEnv derives Caps from environment variables only.
func DetectEnv(getenv func(string) string) Caps {
	term := getenv("TERM")
	prog := getenv("TERM_PROGRAM")
	var c Caps

	switch {
	case term == "" || term == "dumb" || getenv("NO_COLOR") != "":
		c.Color = ColorNone
	case hasAny(getenv("COLORTERM"), "truecolor", "24bit"),
		hasAny(term, "kitty", "ghostty", "alacritty", "wezterm", "foot"),
		prog == "WezTerm" || prog == "ghostty" || prog == "iTerm.app":
		c.Color = ColorTrue
	case strings.Contains(term, "256color"):
		c.Color = Color256
	default:
		c.Color = Color16
	}
	if c.Color == ColorNone {
		return c
	}

	// Multiplexers and Termux do not pass kitty features through reliably;
	// only a probe can say yes there.
	if getenv("TMUX") != "" || getenv("STY") != "" || getenv("TERMUX_VERSION") != "" {
		return c
	}
	kitty := strings.Contains(term, "kitty") || getenv("KITTY_WINDOW_ID") != "" ||
		strings.Contains(term, "ghostty") || prog == "ghostty" ||
		strings.Contains(term, "wezterm") || prog == "WezTerm"
	c.KittyGraphics = kitty
	c.KeyRelease = kitty || term == "foot"
	return c
}

func hasAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// Terminal is what Probe needs: a reader with a read deadline, and a writer.
type Terminal interface {
	io.ReadWriter
	SetReadDeadline(time.Time) error
}

// Result is what a probe learned.
type Result struct {
	// Answered is true when the DA1 reply arrived, so the terminal is
	// listening and the other fields are facts. When false, nothing is known.
	Answered   bool
	Graphics   bool
	KeyRelease bool
}

// Queries sent by Probe, in this order. DA1 goes last.
const (
	queryGraphics = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
)

// Probe sends the capability queries to t and reads the replies until the
// DA1 answer arrives or timeout passes. It sends nothing, and returns an
// error, when t cannot enforce a read deadline (an unbounded read could hang
// the program on a silent terminal). The terminal must be in raw mode.
func Probe(t Terminal, timeout time.Duration) (Result, error) {
	if err := t.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return Result{}, err
	}
	defer t.SetReadDeadline(time.Time{})
	if _, err := io.WriteString(t, queryGraphics+hold.QueryKitty+hold.QueryDA1); err != nil {
		return Result{}, err
	}
	var got []byte
	buf := make([]byte, 256)
	for {
		n, err := t.Read(buf)
		got = append(got, buf[:n]...)
		keys, done := hold.ParseProbeReply(got)
		if done {
			return Result{Answered: true, Graphics: graphicsOK(got), KeyRelease: keys}, nil
		}
		if err != nil {
			return Result{}, nil // timeout or closed: nothing is known
		}
	}
}

// graphicsOK reports whether b holds a kitty graphics reply for the probe
// image (id 31) that says OK.
func graphicsOK(b []byte) bool {
	const head = "\x1b_G"
	for {
		i := bytes.Index(b, []byte(head))
		if i < 0 {
			return false
		}
		b = b[i+len(head):]
		end := bytes.Index(b, []byte("\x1b\\"))
		if end < 0 {
			return false
		}
		ctl, msg, _ := strings.Cut(string(b[:end]), ";")
		if strings.Contains(","+ctl+",", ",i=31,") && msg == "OK" {
			return true
		}
	}
}

// merge folds a probe result into the environment guess. An answering
// terminal is trusted over the environment; a silent one changes nothing.
func merge(c Caps, r Result) Caps {
	if !r.Answered {
		return c
	}
	c.KittyGraphics = r.Graphics
	c.KeyRelease = r.KeyRelease
	c.Probed = true
	return c
}

func shouldProbe(getenv func(string) string, tty bool) bool {
	t := getenv("TERM")
	return tty && t != "" && t != "dumb"
}

// ttyPath is the controlling terminal.
const ttyPath = "/dev/tty"

// probeTimeout bounds how long Detect waits for a terminal to answer.
const probeTimeout = 200 * time.Millisecond

// Detect reports what the terminal supports, using the environment and, when
// stdin and stdout are both terminals, safe queries. It never fails: when it
// cannot probe, the environment alone decides.
//
// The queries go to the controlling terminal opened as /dev/tty, because
// os.Stdin is blocking and cannot enforce a read deadline. Where /dev/tty
// cannot enforce one either (macOS), Probe refuses and the environment
// decides.
func Detect() Caps {
	c := DetectEnv(os.Getenv)
	if !shouldProbe(os.Getenv, tty.IsTerminal(os.Stdin) && tty.IsTerminal(os.Stdout)) {
		return c
	}
	f, err := os.OpenFile(ttyPath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return c
	}
	defer f.Close()
	restore, err := rawMode(ttyPath)
	if err != nil {
		return c
	}
	defer restore()
	r, err := Probe(f, probeTimeout)
	if err != nil {
		return c
	}
	return merge(c, r)
}

// rawMode puts the terminal at path in raw mode using stty (standard library
// only) and returns a function that restores it. It opens its own handle:
// handing a file to a child process makes Go switch it to blocking mode,
// which would take away the read deadline Probe depends on.
func rawMode(path string) (func(), error) {
	h, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	stty := func(args ...string) *exec.Cmd {
		c := exec.Command("stty", args...)
		c.Stdin = h
		return c
	}
	saved, err := stty("-g").Output()
	if err != nil {
		h.Close()
		return nil, err
	}
	if err := stty("raw", "-echo").Run(); err != nil {
		h.Close()
		return nil, err
	}
	state := strings.TrimSpace(string(saved))
	return func() { _ = stty(state).Run(); h.Close() }, nil
}
