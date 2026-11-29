package main

import (
	"errors"
	"os"
)

// sourceKind says where the document comes from.
type sourceKind int

const (
	fromNone     sourceKind = iota // nothing to read: no path, nothing piped
	fromFile                       // a path on the command line
	fromStdin                      // piped or redirected standard input
	fromLast                       // -c: the last document read
	fromFolder                     // a folder on the command line
	fromLibrary                    // -L: the library folder from the config
	followFile                     // --follow with a path: a conversation that grows
	followStdin                    // --follow with piped text
	followFolder                   // --follow with a folder: the newest transcript in it
	followStream                   // osmo converse --lines: the conversation an agent program writes
)

// source is the chosen input.
type source struct {
	kind sourceKind
	path string // for fromFile and fromFolder
}

// selectInput decides where the document comes from. stdinData says standard
// input is a pipe or file rather than a terminal. A path wins over piped data;
// "-" names standard input explicitly.
func selectInput(opts options, stdinData bool) (source, error) {
	switch {
	case opts.resume && opts.path != "":
		return source{}, errors.New("-c resumes the last document and cannot be combined with a path")
	case opts.library && (opts.resume || opts.path != ""):
		return source{}, errors.New("-L lists the library and cannot be combined with -c or a path")
	case opts.follow && (opts.resume || opts.library):
		return source{}, errors.New("--follow reads a file, a folder or standard input and cannot be combined with -c or -L")
	case opts.resume:
		return source{kind: fromLast}, nil
	case opts.library:
		return source{kind: fromLibrary}, nil
	case opts.path == "-":
		if !stdinData {
			return source{}, errors.New("- reads standard input, but nothing is piped in")
		}
		if opts.follow {
			return source{kind: followStdin}, nil
		}
		return source{kind: fromStdin}, nil
	case opts.path != "":
		if info, err := os.Stat(opts.path); err == nil && info.IsDir() {
			if opts.follow {
				return source{kind: followFolder, path: opts.path}, nil
			}
			return source{kind: fromFolder, path: opts.path}, nil
		}
		if opts.follow {
			return source{kind: followFile, path: opts.path}, nil
		}
		return source{kind: fromFile, path: opts.path}, nil
	case stdinData:
		if opts.follow {
			return source{kind: followStdin}, nil
		}
		return source{kind: fromStdin}, nil
	case opts.follow:
		return source{}, errors.New("--follow needs a file to follow or text piped to standard input")
	}
	return source{}, nil
}
