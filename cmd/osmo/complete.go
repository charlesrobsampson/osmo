package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/converse"
)

// sessionInfoFile is where osmo agent records what the running agent can do,
// for osmo complete to read from the person's editor.
const sessionInfoFile = "agent-session.json"

// saveSessionInfo is the OnInfo of an agent: it replaces the recorded info
// with the newest. A failure is logged and never stops the reader.
func (env environment) saveSessionInfo(log *slog.Logger) func(converse.Info) {
	if env.store == nil || env.store.Dir == "" {
		return nil
	}
	return func(info converse.Info) {
		err := os.MkdirAll(env.store.Dir, 0o700)
		data, _ := json.Marshal(info)
		path := filepath.Join(env.store.Dir, sessionInfoFile)
		if err == nil {
			// Renamed into place so an editor that reads while it is written never sees half of it.
			if err = os.WriteFile(path+".tmp", data, 0o600); err == nil {
				err = os.Rename(path+".tmp", path)
			}
		}
		log.Debug("session info", "bytes", len(data), "failed", err != nil)
	}
}

// runCompleteCommand runs osmo complete [--slash|--file] <prefix>, which prints
// the candidates that complete the prefix, one per line and without color, for
// the person's editor to call. handled is false when the first argument is not
// complete.
func runCompleteCommand(args []string, stdout, stderr io.Writer, env environment) (code int, handled bool) {
	if len(args) == 0 || args[0] != "complete" {
		return 0, false
	}
	var slash, file bool
	var prefix []string
	for _, a := range args[1:] {
		switch {
		case a == "--slash":
			slash = true
		case a == "--file":
			file = true
		case a == "--help" || a == "-h":
			usage(stdout)
			return 0, true
		case strings.HasPrefix(a, "-") && a != "-":
			fmt.Fprintf(stderr, "osmo: complete: unknown flag %s\n", a)
			usage(stderr)
			return 2, true
		default:
			prefix = append(prefix, a)
		}
	}
	if slash && file || len(prefix) > 1 {
		fmt.Fprintln(stderr, "osmo: complete: want: osmo complete [--slash|--file] <prefix>")
		usage(stderr)
		return 2, true
	}
	word := strings.Join(prefix, "")
	if !slash && !file {
		slash = strings.HasPrefix(word, "/")
	}
	var candidates []string
	if slash {
		if env.store == nil || env.store.Dir == "" {
			return 0, true
		}
		data, err := os.ReadFile(filepath.Join(env.store.Dir, sessionInfoFile))
		var info converse.Info
		switch {
		case errors.Is(err, os.ErrNotExist): // no agent has run: nothing to offer
		case err != nil:
			fmt.Fprintf(stderr, "osmo: complete: %v\n", err)
			return 1, true
		case json.Unmarshal(data, &info) != nil:
			fmt.Fprintf(stderr, "osmo: complete: %s is not readable: run osmo agent again\n", sessionInfoFile)
			return 1, true
		}
		candidates = converse.Slash(info, word)
	} else {
		if env.getwd == nil {
			fmt.Fprintln(stderr, "osmo: complete: no current folder")
			return 1, true
		}
		cwd, err := env.getwd()
		if err != nil {
			fmt.Fprintf(stderr, "osmo: complete: current folder: %v\n", err)
			return 1, true
		}
		candidates = converse.Files(os.DirFS(cwd), word, converse.MaxFileCandidates)
	}
	for _, c := range candidates {
		fmt.Fprintln(stdout, c)
	}
	return 0, true
}
