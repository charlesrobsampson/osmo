package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/converse"
)

// sendTimeout is how long a send command may take before it is stopped, so a
// stuck command ends instead of holding the reply forever.
const sendTimeout = 30 * time.Second

// converseSpec is what osmo converse adds to the follow of a conversation: who
// is on the other side, and whether the reader starts at speed.
type converseSpec struct {
	adapter converse.Adapter
	speed   bool
}

// converseReplier gives the reply key's text to the adapter.
type converseReplier struct {
	adapter converse.Adapter
	track   *converse.Tracker
	log     *slog.Logger
}

func (r converseReplier) Check() error { return r.adapter.Check() }

func (r converseReplier) Tracker() *converse.Tracker { return r.track }

func (r converseReplier) Append(text string) (string, error) {
	start := time.Now() // for the log only
	err := r.adapter.Send(text)
	r.log.Info("reply", "bytes", len(text), "failed", err != nil, "took", time.Since(start))
	return "", err
}

// runConverseCommand runs osmo converse, which follows a conversation in the
// reader and sends the person's replies to the other side. handled is false
// when the first argument is not converse.
func runConverseCommand(args []string, stdout, stderr io.Writer, env environment) (code int, handled bool) {
	if len(args) == 0 || args[0] != "converse" {
		return 0, false
	}
	fs := flag.NewFlagSet("osmo converse", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	file := fs.String("file", "", "")
	send := fs.String("send", "", "")
	lines := fs.String("lines", "", "")
	speed := fs.Bool("speed", false, "")
	noConfig := fs.Bool("no-config", false, "")
	err := fs.Parse(args[1:])
	switch {
	case err == nil && fs.NArg() > 0:
		err = errors.New("converse takes flags only")
	case err == nil && (*file == "") == (*lines == ""):
		err = errors.New("want one of --file or --lines")
	case err == nil && *send != "" && *file == "":
		err = errors.New("--send goes with --file; --lines sends on the standard input of its command")
	}
	if errors.Is(err, flag.ErrHelp) {
		usage(stdout)
		return 0, true
	}
	if err != nil {
		fmt.Fprintf(stderr, "osmo: converse: %v\n", err)
		usage(stderr)
		return 2, true
	}
	env.noConfig = *noConfig
	cfg := config.Default()
	if !*noConfig {
		if cfg, err = loadConfig(env); err != nil {
			fmt.Fprintf(stderr, "osmo: %v\n", err)
			return 1, true
		}
	}
	var adapter converse.Adapter
	src := source{kind: followFile, path: *file}
	if *file != "" {
		adapter = converse.NewFile(*file, *send, env.runSend())
	} else if adapter, err = converse.NewLines(*lines, env.startAgent()); err != nil {
		fmt.Fprintf(stderr, "osmo: converse: %v\n", err)
		return 1, true
	} else {
		src = source{kind: followStream}
	}
	defer adapter.Close()
	env.converse = &converseSpec{adapter: adapter, speed: *speed}
	if err := openReader(src, cfg, env); err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1, true
	}
	return 0, true
}

func (env environment) runSend() converse.Run {
	if env.run != nil {
		return env.run
	}
	return func(command, stdin string) error {
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Stdin = strings.NewReader(stdin)
		var errs bytes.Buffer
		cmd.Stderr = &errs
		if err := cmd.Run(); err != nil {
			if msg := strings.TrimSpace(errs.String()); msg != "" {
				return fmt.Errorf("%w: %s", err, firstLine(msg))
			}
			return err
		}
		return nil
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func (env environment) startAgent() converse.Start {
	if env.agent != nil {
		return env.agent
	}
	return func(command string) (converse.Process, error) {
		cmd := exec.Command("sh", "-c", command) // its stderr goes nowhere: the screen is the reader's
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return &agentProcess{cmd: cmd, out: out, in: in}, nil
	}
}

// agentProcess is a started agent command.
type agentProcess struct {
	cmd *exec.Cmd
	out io.Reader
	in  io.WriteCloser
}

func (p *agentProcess) Stdout() io.Reader { return p.out }
func (p *agentProcess) Stdin() io.Writer  { return p.in }

func (p *agentProcess) Close() error {
	p.in.Close()
	if p.cmd.Process != nil && p.cmd.ProcessState == nil {
		p.cmd.Process.Signal(os.Interrupt)
	}
	go p.cmd.Wait() // reaps the process; it ends because it was told to
	return nil
}
