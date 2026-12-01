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
	"sync"
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// sendTimeout is how long a send command may take before it is stopped, so a
// stuck command ends instead of holding the reply forever.
const sendTimeout = 30 * time.Second

// maxHintCommands is how many slash commands the editor's header lists.
const maxHintCommands = 20

// agentGrace is how long an agent has to end after being told to when osmo
// converse stops, before it is killed.
const agentGrace = 2 * time.Second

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
	clock   timing.Clock
}

func (r converseReplier) Check() error { return r.adapter.Check() }

// Hint is added under the turn in the editor: what the person can type that the
// agent understands.
func (r converseReplier) Hint() string {
	a, ok := r.adapter.(converse.Agent)
	if !ok {
		return ""
	}
	names := converse.Slash(a.Info(), "")
	if len(names) == 0 {
		return ""
	}
	more := ""
	if len(names) > maxHintCommands {
		more = fmt.Sprintf(" (and %d more)", len(names)-maxHintCommands)
		names = names[:maxHintCommands]
	}
	return "Commands: " + strings.Join(names, " ") + more + "\n@path mentions a file; osmo complete lists commands and files for your editor."
}

func (r converseReplier) Tracker() *converse.Tracker { return r.track }

func (r converseReplier) Append(text string) (string, error) {
	start := r.clock.Now()
	err := r.adapter.Send(text)
	r.log.Info("reply", "bytes", len(text), "failed", err != nil, "took", r.clock.Now().Sub(start))
	return "", err
}

// runConverseCommand runs osmo converse, which follows a conversation in the
// reader and sends the person's replies to the other side. handled is false
// when the first argument is not converse.
func runConverseCommand(args []string, stdout, stderr io.Writer, env environment) (code int, handled bool) {
	if len(args) == 0 || args[0] != "converse" {
		return 0, false
	}
	var command []string
	for i, a := range args {
		if a == "--" {
			args, command = args[:i], args[i+1:]
			break
		}
	}
	fs := flag.NewFlagSet("osmo converse", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	file := fs.String("file", "", "")
	send := fs.String("send", "", "")
	lines := fs.String("lines", "", "")
	resume := fs.String("resume", "", "")
	speed := fs.Bool("speed", false, "")
	noConfig := fs.Bool("no-config", false, "")
	err := fs.Parse(args[1:])
	switch {
	case err == nil && fs.NArg() > 0:
		err = errors.New("converse takes flags only")
	case err == nil && !exactlyOne(*file != "", *lines != "", len(command) > 0):
		err = errors.New("want one of --file or --lines or a command after --")
	case err == nil && *send != "" && *file == "":
		err = errors.New("--send goes with --file; a command or --lines is sent to directly")
	case err == nil && *resume != "" && len(command) == 0:
		err = errors.New("--resume goes with a command after --")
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
	src := source{kind: followStream}
	switch {
	case *file != "":
		adapter, src = converse.NewFile(*file, *send, env.runSend()), source{kind: followFile, path: *file}
	case len(command) > 0:
		if !commandExists("converse", command[0], stderr, env) {
			return 1, true
		}
		opts := converse.StreamOptions{Log: env.followLog(), Thinking: cfg.FollowShow == "all"}
		if *resume != "" {
			if opts.Preload, err = preloadConversation(*resume); err != nil {
				fmt.Fprintf(stderr, "osmo: converse: %v\n", err)
				return 1, true
			}
		}
		adapter, err = converse.NewStreamJSON("exec "+shellJoin(command), env.startAgent(), env.agentClock(), opts)
	default:
		adapter, err = converse.NewLines(*lines, env.startAgent(), env.agentClock())
	}
	if err != nil {
		fmt.Fprintf(stderr, "osmo: converse: %v\n", err)
		return 1, true
	}
	return openConversation("converse", "", adapter, src, cfg, *speed, stderr, env), true
}

// commandExists says, for a command a person gave, whether it can be run, and
// otherwise prints why. A host that starts agents itself knows its own
// commands.
func commandExists(who, name string, stderr io.Writer, env environment) bool {
	if env.agent != nil {
		return true
	}
	if _, err := exec.LookPath(name); err != nil {
		reason := "cannot be run"
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			reason = "not found"
		}
		fmt.Fprintf(stderr, "osmo: %s: %s: %s\n", who, name, reason)
		return false
	}
	return true
}

// openConversation opens the reader on a conversation with adapter on the
// other side, and closes the adapter when the reader ends. who names the
// command in what it prints; hint, when the agent ended badly, is added after
// the reason.
func openConversation(who, hint string, adapter converse.Adapter, src source, cfg config.Config, speed bool, stderr io.Writer, env environment) int {
	defer adapter.Close()
	defer closeOnHangup(func() { adapter.Close() }, func() { os.Exit(129) })()
	env.converse = &converseSpec{adapter: adapter, speed: speed}
	if err := openReader(src, cfg, env); err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1
	}
	if e, ok := adapter.(interface{ Ended() string }); ok && e.Ended() != "" {
		fmt.Fprintf(stderr, "osmo: %s: the agent ended: %s\n", who, e.Ended())
		if hint != "" {
			fmt.Fprintf(stderr, "osmo: %s: %s\n", who, hint)
		}
	}
	return 0
}

// converseTracker follows replies, counting the ones the adapter holds back as
// pending.
func converseTracker(a converse.Adapter) *converse.Tracker {
	t := &converse.Tracker{}
	if q, ok := a.(interface{ Queued() int }); ok {
		t.Queued = q.Queued
	}
	return t
}

func exactlyOne(set ...bool) bool {
	n := 0
	for _, s := range set {
		if s {
			n++
		}
	}
	return n == 1
}

// shellJoin quotes words so that sh -c runs them as they are: an argument the
// caller builds, such as a model name or a tool list, is never split or
// expanded.
func shellJoin(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

func preloadConversation(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("--resume: %w", err)
	}
	defer f.Close()
	text, err := converse.Preload(f)
	if err != nil {
		return "", fmt.Errorf("--resume %s: %w", path, err)
	}
	return text, nil
}

func (env environment) agentClock() timing.Clock {
	if env.sendClock == nil {
		return timing.RealClock{}
	}
	return env.sendClock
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
		cmd := exec.Command("sh", "-c", command)
		ownGroup(cmd)
		errs := &firstBytes{}
		cmd.Stderr = errs // kept for the reason it ended, never drawn: the screen is the reader's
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
		return &agentProcess{cmd: cmd, out: out, in: in, errs: errs, grace: agentGrace}, nil
	}
}

// agentProcess is a started agent command.
type agentProcess struct {
	cmd    *exec.Cmd
	out    io.Reader
	in     io.WriteCloser
	errs   *firstBytes
	grace  time.Duration // how long it has to end after it is told to
	once   sync.Once
	waited error
}

func (p *agentProcess) Stdout() io.Reader { return p.out }
func (p *agentProcess) Stdin() io.Writer  { return p.in }

// wait reaps the process; only the first call does, and every caller sees its
// result after it returned.
func (p *agentProcess) wait() error {
	p.once.Do(func() { p.waited = p.cmd.Wait() })
	return p.waited
}

// Exit says how the agent ended, when it has within the grace period: its exit
// status and the first line it wrote to its standard error. A clean end is "".
func (p *agentProcess) Exit() string {
	ended := make(chan struct{})
	go func() { p.wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(p.grace):
		return ""
	}
	if p.waited == nil {
		return ""
	}
	reason := p.waited.Error()
	if line := firstLine(strings.TrimSpace(p.errs.String())); line != "" {
		reason += ": " + line
	}
	return reason
}

// Close asks the agent to end and kills it when it has not within the grace
// period, then waits for it, so nothing is left running.
func (p *agentProcess) Close() error {
	p.in.Close()
	_ = signalGroup(p.cmd, os.Interrupt)
	ended := make(chan struct{})
	go func() { p.wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(p.grace):
		_ = signalGroup(p.cmd, os.Kill)
		<-ended
	}
	// Whatever the agent started and left running (a shell ignores SIGINT in a
	// background job) would otherwise outlive the conversation.
	_ = signalGroup(p.cmd, os.Kill)
	return nil
}

// firstBytes keeps the start of what is written to it: the first lines of an
// error say the most.
type firstBytes struct {
	mu sync.Mutex
	b  []byte
}

func (f *firstBytes) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if room := 2048 - len(f.b); room > 0 {
		f.b = append(f.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (f *firstBytes) String() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.b)
}
