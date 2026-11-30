// Command fakeagent is a scripted agent CLI for trying `osmo agent` with a
// second profile. It speaks a small line format that is not stream-json, so
// the profile pipes it through `fakeagent adapter`:
//
//	fakeagent [--resume id]   greets, then answers every line on its input
//	fakeagent adapter         turns its output into the conversation form
//
// What it says: "say <text>" is a line of speech, "end" closes the turn. It
// has no slash commands, modes or model, so osmo shows none.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "adapter" {
		if err := adapt(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "fakeagent adapter:", err)
			os.Exit(1)
		}
		return
	}
	if err := agent(args, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent:", err)
		os.Exit(1)
	}
}

func agent(args []string, in io.Reader, out io.Writer) error {
	greeting := "Hello from fakeagent."
	if len(args) == 2 && args[0] == "--resume" {
		greeting = "Resuming " + args[1] + "."
	}
	if _, err := fmt.Fprintf(out, "say %s\nend\n", greeting); err != nil {
		return err
	}
	sc := newScanner(in)
	for sc.Scan() {
		if _, err := fmt.Fprintf(out, "say You said: %s\nend\n", sc.Text()); err != nil {
			return err
		}
	}
	return sc.Err()
}

func adapt(in io.Reader, out io.Writer) error {
	sc := newScanner(in)
	open := false
	for sc.Scan() {
		line := sc.Text()
		if line == "end" {
			open = false
			continue
		}
		if !open {
			if _, err := io.WriteString(out, "\n=== agent ===\n"); err != nil {
				return err
			}
			open = true
		}
		line = strings.TrimPrefix(line, "say ")
		// A line of speech that looks like a turn marker would start a turn.
		if strings.HasPrefix(line, "=== ") && strings.HasSuffix(line, " ===") {
			line = " " + line
		}
		if _, err := io.WriteString(out, line+"\n"); err != nil {
			return err
		}
	}
	return sc.Err()
}

// newScanner reads lines up to 10 MB, far past a pasted reply.
func newScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 10<<20)
	return sc
}
