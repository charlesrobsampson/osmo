package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const version = "0.0.0"

// options holds the parsed command line.
type options struct {
	path    string // document to read; empty means none given
	resume  bool   // -c: continue the last document
	follow  bool   // --follow: keep reading as the input grows
	version bool   // --version: print the version and exit
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses args and returns the process exit code. It does nothing beyond
// parsing yet.
func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args, stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		usage(stdout)
		return 0
	case err != nil:
		// The flag package has already printed its own error for flag
		// problems; ours are printed here.
		if !errors.Is(err, errFlag) {
			fmt.Fprintf(stderr, "osmo: %v\n", err)
		}
		usage(stderr)
		return 2
	}
	if opts.version {
		fmt.Fprintf(stdout, "osmo %s\n", version)
	}
	return 0
}

// errFlag marks errors the flag package has already reported on stderr.
var errFlag = errors.New("flag error")

// parseArgs parses the command line: osmo [flags] [path].
func parseArgs(args []string, stderr io.Writer) (options, error) {
	var opts options
	fs := flag.NewFlagSet("osmo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {} // run prints usage itself, on the right stream
	fs.BoolVar(&opts.resume, "c", false, "continue: resume the last document")
	fs.BoolVar(&opts.follow, "follow", false, "keep reading as the input grows")
	fs.BoolVar(&opts.version, "version", false, "print the version and exit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, err
		}
		return opts, fmt.Errorf("%w: %w", errFlag, err)
	}
	switch fs.NArg() {
	case 0:
	case 1:
		opts.path = fs.Arg(0)
	default:
		// The flag package stops at the first non-flag, so a flag after the
		// path shows up here as an extra argument.
		for _, a := range fs.Args()[1:] {
			if strings.HasPrefix(a, "-") && a != "-" {
				return opts, fmt.Errorf("%s: flags must come before the path", a)
			}
		}
		return opts, errors.New("too many arguments: want at most one path")
	}
	if opts.resume && opts.path != "" {
		return opts, errors.New("-c resumes the last document and cannot be combined with a path")
	}
	return opts, nil
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage: osmo [flags] [path]

flags:
  -c           continue: resume the last document
  --follow     keep reading as the input grows
  --version    print the version and exit
  --help       show this help
`)
}
