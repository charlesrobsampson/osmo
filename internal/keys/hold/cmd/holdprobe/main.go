// Command holdprobe prints what a terminal sends for key presses, so you can
// see whether it supports the kitty keyboard protocol (press, repeat and
// release events) and what the repeat timing looks like.
//
// Hold j or k and release it. Press q (or Ctrl-C) to quit. Use -plain to skip
// the kitty protocol and see only what a plain terminal sends.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charlesrobsampson/osmo/internal/keys/hold"
)

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func main() {
	plain := flag.Bool("plain", false, "do not enable the kitty keyboard protocol")
	flag.Parse()

	restore, err := rawMode()
	if err != nil {
		fmt.Fprintln(os.Stderr, "holdprobe: needs a terminal on stdin:", err)
		os.Exit(1)
	}
	kitty := false
	cleanup := func() {
		if kitty {
			fmt.Print(hold.DisableKitty)
		}
		restore()
	}
	defer cleanup()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() { <-sig; cleanup(); os.Exit(130) }()

	in := make(chan []byte)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				in <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				close(in)
				return
			}
		}
	}()

	if !*plain {
		kitty = detectKitty(in)
		if kitty {
			fmt.Print(hold.EnableKitty)
		}
	}
	out("kitty keyboard protocol: %v\r\n", kitty)
	out("hold j or k; q quits\r\n")

	cfg := hold.Config{Protocol: kitty}
	h := hold.New(cfg, realClock{})
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	var last time.Time
	var pending []byte
	for {
		select {
		case b, ok := <-in:
			if !ok {
				return
			}
			now := time.Now()
			gap := "      -"
			if !last.IsZero() {
				gap = fmt.Sprintf("%4dms", now.Sub(last).Milliseconds())
			}
			last = now
			evs, rest := hold.Parse(append(pending, b...))
			pending = rest
			out("%s  bytes % x  %q\r\n", gap, b, b)
			for _, e := range evs {
				if e.Key == 'q' && e.Kind == hold.Press || e.Key == 3 {
					return
				}
				out("        event %s %s  -> %s\r\n", name(e.Key), kind(e.Kind), act(h.Feed(e)))
			}
		case <-tick.C:
			if a := h.Tick(); a.Kind != hold.None {
				out("        timeout   -> %s\r\n", act(a))
			}
		}
	}
}

func out(format string, a ...any) { fmt.Printf(format, a...) }

func name(r rune) string { return fmt.Sprintf("%q", r) }

func kind(k hold.Kind) string { return [...]string{"press", "repeat", "release"}[k] }

func act(a hold.Action) string {
	n := [...]string{"none", "step", "begin-hold", "stop"}[a.Kind]
	if a.Kind == hold.None {
		return n
	}
	return n + [...]string{"", " forward", " back"}[a.Dir]
}

// detectKitty asks the terminal for its kitty flags, followed by a DA1 query
// as a sentinel: every terminal answers DA1, and only kitty-capable ones
// answer the flags query first.
func detectKitty(in <-chan []byte) bool {
	fmt.Print(hold.QueryKitty + hold.QueryDA1)
	var got strings.Builder
	timeout := time.After(500 * time.Millisecond)
	for {
		select {
		case b, ok := <-in:
			if !ok {
				return false
			}
			got.Write(b)
			s := got.String()
			if strings.Contains(s, "\x1b[?") && strings.Contains(s, "u") && hasFlagsReply(s) {
				return true
			}
			if strings.HasSuffix(s, "c") && strings.Contains(s, "\x1b[?") {
				return false // DA1 answered without a flags reply
			}
		case <-timeout:
			return false
		}
	}
}

// hasFlagsReply reports whether s holds ESC [ ? digits u.
func hasFlagsReply(s string) bool {
	for i := 0; i+3 < len(s); i++ {
		if s[i] == 0x1b && s[i+1] == '[' && s[i+2] == '?' {
			j := i + 3
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j < len(s) && s[j] == 'u' && j > i+3 {
				return true
			}
		}
	}
	return false
}

// rawMode puts the terminal in raw mode using stty (standard library only)
// and returns a function that restores it.
func rawMode() (func(), error) {
	get := exec.Command("stty", "-g")
	get.Stdin = os.Stdin
	saved, err := get.Output()
	if err != nil {
		return nil, err
	}
	run := func(args ...string) error {
		c := exec.Command("stty", args...)
		c.Stdin = os.Stdin
		return c.Run()
	}
	if err := run("raw", "-echo"); err != nil {
		return nil, err
	}
	state := strings.TrimSpace(string(saved))
	return func() { _ = run(state) }, nil
}
