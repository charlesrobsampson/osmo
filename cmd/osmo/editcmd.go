package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/charlesrobsampson/osmo/edit"
)

// runEditCommand runs osmo edit, which opens the person's editor on a file or
// on a new draft. handled is false when the first argument is not edit.
func runEditCommand(args []string, stdout, stderr io.Writer, env environment) (code int, handled bool) {
	if len(args) == 0 || args[0] != "edit" {
		return 0, false
	}
	fs := flag.NewFlagSet("osmo edit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	contextFile := fs.String("context", "", "file whose text is shown above the draft")
	comment := fs.String("comment", "", "comment prefix for the context lines")
	placement := fs.String("placement", "", "beside, below, window or replace")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 1 {
		if err == nil {
			err = fmt.Errorf("want at most one file")
		}
		fmt.Fprintf(stderr, "osmo: edit: %v\n", err)
		usage(stderr)
		return 2, true
	}
	place, err := edit.ParsePlacement(*placement)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: edit: %v\n", err)
		return 2, true
	}
	req := edit.Request{Path: fs.Arg(0), Comment: *comment, Placement: place, Getenv: env.getenv}
	if *contextFile != "" {
		b, err := os.ReadFile(*contextFile)
		if err != nil {
			fmt.Fprintf(stderr, "osmo: edit: read context: %v\n", err)
			return 1, true
		}
		req.Context = string(b)
	}
	// Standard output carries the text, so the editor draws on standard error
	// when it is not a terminal.
	if env.isTerminal != nil && !env.isTerminal() {
		req.Stdout = os.Stderr
	}
	// Ctrl-C ends the run through the context, so the draft is still removed.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	res, err := edit.Run(ctx, req)
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "osmo: edit: %v\n", err)
		if errors.Is(err, edit.ErrContextWithPath) {
			return 2, true
		}
		return 1, true
	case res.Cancelled:
		return 1, true
	case req.Path == "":
		fmt.Fprint(stdout, res.Text)
	}
	return 0, true
}
