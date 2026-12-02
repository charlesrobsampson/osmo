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
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/conversation"
	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/atomicfile"
	"github.com/charlesrobsampson/osmo/internal/block/caps"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/follow"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
	"github.com/charlesrobsampson/osmo/reader"
)

const version = "0.0.0"

// options holds the parsed command line.
type options struct {
	path     string   // document to read; empty means none given
	session  string   // with --follow: the session of the agent profile that path names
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
	if code, ok := runConverseCommand(args, stdout, stderr, env); ok {
		return code
	}
	if code, ok := runAgentCommand(args, stdout, stderr, env); ok {
		return code
	}
	if code, ok := runCompleteCommand(args, stdout, stderr, env); ok {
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
	if opts.follow && opts.path != "" {
		if err := followProfileSession(&opts, cfg, &env); err != nil {
			fmt.Fprintf(stderr, "osmo: %v\n", err)
			return 1
		}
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
	var followResult *convo.Result
	var following *follow.Feed
	switch {
	case env.converse != nil:
		d = &doc.Document{} // the conversation component follows its own adapter
	case src.kind == followFile || src.kind == followStdin || src.kind == followFolder:
		followResult, following, err = openFollow(src, cfg, env)
		if following != nil {
			defer following.Close()
			d = followResult.Doc()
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
	keepsPlace := src.kind == fromFile && env.store != nil && env.store.Dir != ""
	preset, bind := cfg.KeyBindings()
	if _, err := keys.FromConfig(preset, bind); err != nil {
		return readEnd{}, fmt.Errorf("config file: keys: %w", err)
	}
	ro := readerOptions(cfg)
	theme := reader.Theme(ro.Theme)
	color, altScreen := screenCaps(cfg, env.getenv)
	opts := reader.Options{
		Color:      color,
		Theme:      &theme,
		Keys:       bind,
		KeyPreset:  preset,
		Mouse:      altScreen && env.getenv("OSMO_MOUSE") != "0",
		KeyRelease: true,
		Mode:       ro.Mode,
		Preset:     ro.Preset,
		SaveEvery:  ro.SaveEvery,
		WPM:        cfg.WPM,
		Viewer:     env.opener,
	}
	title := filepath.Base(path)
	if src.kind == fromStdin {
		title = "stdin"
	} else if abs, err := filepath.Abs(path); err == nil {
		opts.ImageDir = filepath.Dir(abs)
		opts.ImageResolver = bookImages(path, env.store)
	}
	if src.kind == followStream {
		title = "converse"
	}
	if d.Title() != "" {
		title = d.Title()
	}
	if env.converse != nil {
		opts.Mode = "page"
		if env.converse.speed {
			opts.Mode = "pivot"
		}
	}
	var end readEnd
	// Piped text has no name to remember it by, so only files resume and
	// become the document -c continues.
	if keepsPlace {
		opts.Store, opts.Key = reader.DirStore(env.store.Dir), path
		if at >= 0 {
			opts.StartPos = &at
		}
	}
	input, closeInput, err := env.keys()
	if err != nil {
		return readEnd{}, err
	}
	defer closeInput()
	if keepsPlace {
		clock := env.clock
		if clock == nil {
			clock = timing.RealClock{}
		}
		// Best effort, and silent unless OSMO_LOG is on.
		n, err := env.store.SweepTemps(clock.Now())
		if cfg, cerr := env.configPath(); cerr == nil {
			cn, cerr := atomicfile.SweepStale(filepath.Dir(cfg), clock.Now(), atomicfile.StaleAge)
			n, err = n+cn, errors.Join(err, cerr)
		}
		if n > 0 || err != nil {
			env.followLog().Info("swept stale temp files", "removed", n, "failed", err != nil)
		}
		// Only a document that is about to be shown becomes the last one.
		// Best effort: not knowing it costs only -c.
		_ = env.store.SaveLast(path)
		_ = env.store.AddRecent(path)
	}
	// Asking the terminal what it draws costs a moment, so only a document
	// with an image asks.
	var imageCaps caps.Caps
	if env.caps != nil {
		for _, b := range d.Blocks() {
			if b.Kind == doc.BlockImage {
				imageCaps = env.caps()
				break
			}
		}
	}
	followed := following != nil || env.converse != nil
	var followRead convo.Options
	if followed {
		if followRead, err = conversationOptions(cfg, env); err != nil {
			return readEnd{}, err
		}
	}
	var labeler tui.Labeler
	if followed {
		var closeLabels func() error
		labeler, closeLabels = labelOptions(cfg, env)
		defer closeLabels() // a file that was never opened has nothing to lose
	}
	settings := &liveSettings{cfg: cfg, base: cfg, getenv: env.getenv}
	if back != nil {
		settings = back.settings
	}
	end.settings = settings
	settings.path, settings.pathErr = env.configPath()
	if env.noConfig {
		settings.pathErr = errors.New("not saved: the config file is off for this run (--no-config)")
	}
	opts.OsmoProgramTune = func(o *tui.Options, pacing *timing.Config) {
		wpm := pacing.WPM
		*pacing = timingConfig(cfg)
		pacing.WPM = wpm
		o.Title = title
		o.Long, o.LongLen, o.TitleMode, o.TreeNumbers, o.Blocks = ro.Long, ro.LongLen, ro.TitleMode, ro.TreeNumbers, ro.Blocks
		o.Arrangement, o.Layout, o.Panes = ro.Arrangement, ro.Layout, ro.Panes
		o.Caps = imageCaps
		o.Clipboard, o.Copy = nil, env.copy
		o.Settings = settings
		o.ClickPlay = env.getenv("OSMO_CLICK_PLAY") == "1"
		if back != nil {
			o.Session = &back.session
		}
		if !keepsPlace {
			o.Save, o.Marks, o.SaveMarks = nil, state.Marks{}, nil
		} else {
			if p, err := filepath.Abs(path); err == nil {
				o.Path = p
			}
			o.Globals = env.store.Globals
			o.SetGlobal = func(r rune, pos int) error { return env.store.SetGlobal(r, path, pos) }
			o.OpenDoc = func(p string, pos int) (tea.Cmd, error) {
				// Checked before the reader quits, so a document that is gone
				// leaves the session where it is.
				if _, err := doc.Load(p); err != nil {
					return nil, err
				}
				end.switchTo = &state.Global{Path: p, Pos: pos}
				return tea.Quit, nil
			}
			o.Explore = func(r tui.Return) (tea.Cmd, error) {
				end.explore = &r
				return tea.Quit, nil
			}
		}
		if following != nil {
			o.Conversation, o.Feed = followResult, following
			o.SpeakerLabel = cfg.FollowSpeaker == "label"
			o.Timestamps, o.Location = cfg.FollowTimestamps == "on", env.zone
			o.Reply, o.ReplyWhy = replyOptions(src, cfg, env, followRead)
		}
		if env.converse != nil {
			o.EndKey = "" // ctrl+d ends a conversation inside a host; osmo keeps its own keys
		}
		if followed {
			o.Labeler, o.AssumeRightAfter = labeler, time.Duration(cfg.LabelsAssumeRight*float64(time.Second))
			o.Edit = env.edit
			if o.Edit == nil {
				o.Edit = func(req edit.Request) tea.Cmd {
					req.Getenv = env.getenv
					return edittea.Cmd(req)
				}
			}
		}
	}
	if env.converse != nil {
		c, err := conversation.New(conversation.Options{
			Adapter:      env.converse.adapter,
			Read:         followRead,
			SpeakerLabel: cfg.FollowSpeaker == "label",
			Timestamps:   cfg.FollowTimestamps == "on",
			Location:     env.zone,
			Clock:        readerClock(env.clock),
			Files:        env.fileCandidates,
			Log:          env.followLog(),
			Reader:       opts,
		})
		if err != nil {
			return readEnd{}, fmt.Errorf("start conversation: %w", err)
		}
		defer c.Close()
		err = env.start(newConversationProgram(c, altScreen), input)
		return end, err
	}
	r, err := reader.New(d, opts)
	if err != nil {
		return readEnd{}, fmt.Errorf("start reader: %w", err)
	}
	err = env.start(newProgram(r, altScreen), input)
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
	case 2:
		if opts.follow && !strings.HasPrefix(fs.Arg(1), "-") {
			opts.path, opts.session = fs.Arg(0), fs.Arg(1)
			break
		}
		fallthrough
	default:
		// The flag package stops at the first non-flag, so a flag after the
		// path shows up here as an extra argument.
		for _, a := range fs.Args()[1:] {
			if strings.HasPrefix(a, "-") && a != "-" {
				return opts, fmt.Errorf("%s: flags must come before the path", a)
			}
		}
		return opts, errors.New("too many arguments: want at most one path (--follow also takes an agent profile and a session)")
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
       osmo converse flags [-- command ...]  follow a conversation and send your replies to the other side
       osmo agent cli [session|latest] [flags] [-- words ...]  talk to an agent CLI, such as claude, from its profile
       osmo complete [--slash|--file] prefix  print the slash commands or files that complete a prefix, for your editor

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

osmo converse flags:
  --file path     the conversation file to follow (turn markers or JSON lines)
  --send command  run for each reply, with the reply on its standard input
  --lines command talk to a program instead: each line it writes is its answer, each reply one line on its standard input
  -- command ...  run an agent that speaks Claude Code's stream-json (claude -p --input-format stream-json --output-format stream-json ...) and talk to it
  --resume path   with a command: show this conversation (turn markers or JSON lines) before the agent speaks
  --speed         start in pivot mode, one word at a time; without it the conversation opens in page mode
  --no-config     ignore the config file

osmo agent flags:
  --speed         start in pivot mode, as for converse
  --no-config     use only the built-in profile
  osmo --follow cli [session|latest]  read a session of the profile without starting the agent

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
