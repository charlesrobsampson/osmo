package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

const version = "0.0.0"

// options holds the parsed command line.
type options struct {
	path     string   // document to read; empty means none given
	resume   bool     // -c: continue the last document
	follow   bool     // --follow: keep reading as the input grows
	format   string   // --format: auto, text, jsonl or the name of an adapter
	role     string   // --role: the role of a reply, beating reply.role in the config
	version  bool     // --version: print the version and exit
	long     tui.Long // --long: how a long token is shown
	longSet  bool     // --long was given, so it beats the config file
	noConfig bool     // --no-config: ignore the config file
	layout   string   // --layout: a preset or saved layout to start in
	theme    string   // --theme: a saved theme to start with
	library  bool     // -L, --library: list the library folder instead of the current directory
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses args and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	return runWith(args, stdout, stderr, systemEnv())
}

// runWith is run with the outside world passed in, so tests need no terminal.
func runWith(args []string, stdout, stderr io.Writer, env environment) int {
	if code, ok := runConfigCommand(args, stdout, stderr, env); ok {
		return code
	}
	if code, ok := runKeysCommand(args, stdout, stderr, env); ok {
		return code
	}
	if code, ok := runEditCommand(args, stdout, stderr, env); ok {
		return code
	}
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
		return 0
	}
	env.noConfig = opts.noConfig
	env.format, env.role = opts.format, opts.role
	cfg := config.Default()
	if !opts.noConfig {
		if cfg, err = loadConfig(env); err != nil {
			fmt.Fprintf(stderr, "osmo: %v\n", err)
			return 1
		}
	}
	if opts.longSet {
		cfg.Long = opts.long.String()
	}
	if opts.layout != "" {
		cfg, err = cfg.UseLayout(opts.layout)
	}
	if err == nil && opts.theme != "" {
		cfg, err = cfg.UseTheme(opts.theme)
	}
	if err != nil {
		if opts.noConfig {
			err = fmt.Errorf("%w; --no-config leaves the config file out", err)
		}
		fmt.Fprintf(stderr, "osmo: --%v\n", err)
		return 1
	}
	stdinData := env.stdinData != nil && env.stdinData()
	src, err := selectInput(opts, stdinData)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1
	}
	if src.kind == fromNone && (env.getwd == nil || !env.isTerminal()) {
		return 0
	}
	if src.kind == fromNone || src.kind == fromFolder || src.kind == fromLibrary {
		if src.kind != fromNone && !env.isTerminal() {
			fmt.Fprintln(stderr, "osmo: the explorer needs a terminal on standard output")
			return 1
		}
		root := src.path
		if src.kind == fromLibrary {
			if root, err = libraryFolder(cfg, env); err != nil {
				fmt.Fprintf(stderr, "osmo: %v\n", err)
				return 1
			}
		}
		if err := openExplorer(cfg, env, root); err != nil {
			fmt.Fprintf(stderr, "osmo: %v\n", err)
			return 1
		}
		return 0
	}
	if src.kind == fromLast {
		path, ok := env.store.Last()
		if !ok {
			fmt.Fprintln(stderr, "osmo: no document to continue yet; open one with: osmo <file>")
			return 1
		}
		if _, err := os.Stat(path); err != nil {
			fmt.Fprintf(stderr, "osmo: the last document, %s, can no longer be read; open another with: osmo <file>\n", path)
			return 1
		}
		src = source{kind: fromFile, path: path}
	}
	if err := openReader(src, cfg, env); err != nil {
		fmt.Fprintf(stderr, "osmo: %v\n", err)
		return 1
	}
	return 0
}

// openReader loads the document and runs the reader on it, paused at the
// first word, or at the saved place for a file.
func openReader(src source, cfg config.Config, env environment) error {
	if !env.isTerminal() {
		return errors.New("the reader needs a terminal on standard output")
	}
	at := -1
	var back *comeBack
	for {
		next, err := readOnce(src, at, cfg, env, back)
		if err != nil || (next.switchTo == nil && next.explore == nil) {
			return err
		}
		src, at, back = source{kind: fromFile}, -1, nil
		switch {
		case next.switchTo != nil:
			src.path, at = next.switchTo.Path, next.switchTo.Pos
		case next.explore != nil:
			document := next.explore.Path
			dir := filepath.Dir(document)
			tree := explorer.New(os.DirFS(dir), explorer.ShowText)
			if i := slices.IndexFunc(tree.Rows(), func(r explorer.Row) bool { return r.Path == filepath.Base(document) }); i >= 0 {
				tree.Move(i - tree.Cursor())
			}
			picked, _, err := pickFile(dir, tree, true, next.settings.cfg, env)
			if err != nil {
				return err
			}
			// The open document is under the cursor, so enter on it is a way back too.
			if picked == "" || picked == document {
				src.path, back = document, &comeBack{next.settings, next.explore.Session}
			} else {
				src.path = picked
			}
		}
	}
}

// comeBack is what a reader that left for the explorer needs to start again
// as it was left: the settings it had changed and the rest of its session.
type comeBack struct {
	settings *liveSettings
	session  tui.Session
}

// readEnd is how a reader ended, when it did not simply quit: switchTo is the
// document a capital mark asked for, explore the explorer the reader asked for.
type readEnd struct {
	switchTo *state.Global
	explore  *tui.Return
	settings *liveSettings
}

// readOnce runs the reader on one document until it quits. at, when not
// negative, is where to start instead of the saved place; back, when not nil,
// restores what a reader that went to the explorer had changed.
func readOnce(src source, at int, cfg config.Config, env environment, back *comeBack) (readEnd, error) {
	var d *doc.Document
	var err error
	path := src.path
	var conversation *convo.Result
	var following *feed
	switch {
	case src.kind == followFile || src.kind == followStdin || src.kind == followFolder:
		conversation, following, err = openFollow(src, cfg, env)
		if following != nil {
			defer following.Close()
			d = conversation.Doc()
		}
	case src.kind == fromStdin:
		if env.stdin == nil {
			return readEnd{}, errors.New("no standard input")
		}
		d, err = doc.Read(env.stdin, "standard input", doc.FormatAuto)
	default:
		d, err = doc.Load(path)
	}
	if err != nil {
		return readEnd{}, err
	}
	if back != nil {
		cfg = back.settings.cfg
	}
	engine := timing.New(d, timingConfig(cfg), timing.RealClock{})
	var save func(pos, wpm int) error
	topts := readerOptions(cfg)
	keymap, err := keys.FromConfig(cfg.KeyBindings())
	if err != nil {
		return readEnd{}, fmt.Errorf("config file: keys: %w", err)
	}
	topts.Title = filepath.Base(path)
	if src.kind == fromStdin {
		topts.Title = "stdin"
	} else if abs, err := filepath.Abs(path); err == nil {
		topts.ImageDir = filepath.Dir(abs)
	}
	var end readEnd
	// Piped text has no name to remember it by, so only files resume and
	// become the document -c continues.
	if src.kind == fromFile && env.store != nil && env.store.Dir != "" {
		// Resume where the last run left off. A saved position is clamped to
		// this document, and no file at all means the start.
		r := env.store.Load(path, d.WordCount())
		if r.WPM > 0 {
			engine.SetWPM(r.WPM)
		}
		engine.Seek(r.Pos)
		// A failed save must never stop the reader: the model only retries it.
		save = func(pos, wpm int) error { return env.store.Save(path, state.Resume{Pos: pos, WPM: wpm}) }
		if at >= 0 {
			engine.Seek(at)
		}
		if p, err := filepath.Abs(path); err == nil {
			topts.Path = p
		}
		topts.Marks = env.store.LoadMarks(path, d.WordCount())
		topts.SaveMarks = func(m state.Marks) error { return env.store.SaveMarks(path, m) }
		topts.Globals = env.store.Globals
		topts.SetGlobal = func(r rune, pos int) error { return env.store.SetGlobal(r, path, pos) }
		topts.OpenDoc = func(p string, pos int) (tea.Cmd, error) {
			// Checked before the reader quits, so a document that is gone
			// leaves the session where it is.
			if _, err := doc.Load(p); err != nil {
				return nil, err
			}
			end.switchTo = &state.Global{Path: p, Pos: pos}
			return tea.Quit, nil
		}
		topts.Explore = func(r tui.Return) (tea.Cmd, error) {
			end.explore = &r
			return tea.Quit, nil
		}
	}
	input, closeInput, err := env.keys()
	if err != nil {
		return readEnd{}, err
	}
	defer closeInput()
	if src.kind == fromFile && env.store != nil && env.store.Dir != "" {
		// Only a document that is about to be shown becomes the last one.
		// Best effort: not knowing it costs only -c.
		_ = env.store.SaveLast(path)
		_ = env.store.AddRecent(path)
	}
	color, altScreen := screenCaps(cfg, env.getenv)
	// Asking the terminal what it draws costs a moment, so only a document
	// with an image asks.
	if env.caps != nil {
		for _, b := range d.Blocks() {
			if b.Kind == doc.BlockImage {
				topts.Caps = env.caps()
				break
			}
		}
	}
	if following != nil {
		topts.Conversation, topts.Feed = conversation, following
		topts.SpeakerLabel = cfg.FollowSpeaker == "label"
		read, err := conversationOptions(cfg, env)
		if err != nil {
			return readEnd{}, err
		}
		topts.Reply, topts.ReplyWhy = replyOptions(src, cfg, env, read)
		topts.Edit = env.edit
		if topts.Edit == nil {
			topts.Edit = func(req edit.Request) tea.Cmd {
				req.Getenv = env.getenv
				return edittea.Cmd(req)
			}
		}
	}
	topts.ImageOpener = env.opener
	topts.Color, topts.AltScreen, topts.Save, topts.Copy = color, altScreen, save, env.copy
	settings := &liveSettings{cfg: cfg, base: cfg, getenv: env.getenv}
	if back != nil {
		settings = back.settings
	}
	end.settings = settings
	settings.path, settings.pathErr = env.configPath()
	if env.noConfig {
		settings.pathErr = errors.New("not saved: the config file is off for this run (--no-config)")
	}
	topts.Settings = settings
	topts.Mouse = altScreen && env.getenv("OSMO_MOUSE") != "0"
	topts.ClickPlay = env.getenv("OSMO_CLICK_PLAY") == "1"
	m := tui.New(d, engine, topts).WithKeymap(keymap)
	if back != nil {
		m = m.WithSession(back.session)
	}
	err = env.start(m, input)
	return end, err
}

// errFlag marks errors the flag package has already reported on stderr.
var errFlag = errors.New("flag error")

// parseArgs parses the command line: osmo [flags] [path].
func parseArgs(args []string, stderr io.Writer) (options, error) {
	var opts options
	fs := flag.NewFlagSet("osmo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {} // run prints usage itself, on the right stream
	// Descriptions live in usage(), the only place they are printed.
	fs.BoolVar(&opts.resume, "c", false, "")
	fs.BoolVar(&opts.follow, "follow", false, "")
	fs.StringVar(&opts.format, "format", "", "")
	fs.StringVar(&opts.role, "role", "", "")
	fs.BoolVar(&opts.library, "library", false, "")
	fs.BoolVar(&opts.library, "L", false, "")
	fs.BoolVar(&opts.version, "version", false, "")
	fs.BoolVar(&opts.noConfig, "no-config", false, "")
	fs.StringVar(&opts.layout, "layout", "", "")
	fs.StringVar(&opts.theme, "theme", "", "")
	fs.Func("long", "", func(s string) (err error) {
		opts.long, err = tui.ParseLong(s)
		opts.longSet = err == nil
		return err
	})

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
	if opts.format != "" && !opts.follow {
		return opts, errors.New("--format says how to read a conversation and goes with --follow")
	}
	if opts.role != "" && !opts.follow {
		return opts, errors.New("--role is the role of a reply to a conversation and goes with --follow")
	}
	return opts, nil
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage: osmo [flags] [path]
       osmo                 list the files under this directory and pick one
       osmo folder          list the files under a folder and pick one
       osmo -L              list the library folder set in the config file
       osmo init            write the config file with every setting at its default
       osmo config check    check the config file
       osmo keys            list the keys in use and any clash
       osmo colors          show the 256 colors with their numbers, and the ones in use
       osmo edit [flags] [file]  edit a file, or write a new text, in your own editor

flags:
  -c           continue: resume the last document
  --follow     keep reading as the input grows; a folder follows its newest .jsonl file
  --format name  how --follow reads: auto (default), text, jsonl, claude-code or a tool from the config
  --role name  the role of a reply made with the reply key in a followed file (default: reply.role in the config, else user)
  -L, --library  list the library folder from the config file instead of this directory
  --layout name  start in a preset or a layout saved with :w -l -n name
  --theme name   start with colors saved with :w -c -n name
  --long mode  show long tokens (paths, URLs, identifiers) as ticker (default), split or whole
  --no-config  ignore the config file
  --version    print the version and exit
  --help       show this help

osmo edit flags:
  --context file    show this text above the draft as comment lines
  --comment prefix  prefix of the context lines (default "# ")
  --placement p     beside (default), below, window or replace; outside tmux the editor takes the terminal
`)
}

// keys is where the keyboard comes from (nil means standard input) and how to
// let it go.
func (env environment) keys() (io.Reader, func(), error) {
	if env.keyboard == nil {
		return nil, func() {}, nil
	}
	input, err := env.keyboard()
	if err != nil {
		return nil, nil, err
	}
	if c, ok := input.(io.Closer); ok {
		return input, func() { c.Close() }, nil
	}
	return input, func() {}, nil
}
