package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/converse"
)

// resumeHint is said after an agent that was started on a session ended: the
// likeliest reason is another writer, and the child's own words are shown
// with it, never matched.
const resumeHint = "if the session is open in another terminal, close it first: two writers would diverge"

// agentProfiles is the profiles osmo agent knows: the built-in Claude profile
// and the config's, which replace a built-in of the same name.
func agentProfiles(cfg config.Config) []converse.Profile {
	profiles := []converse.Profile{converse.Claude()}
	for _, p := range cfg.AgentProfiles() {
		if i := slices.IndexFunc(profiles, func(q converse.Profile) bool { return q.Name == p.Name }); i >= 0 {
			profiles = slices.Delete(profiles, i, i+1)
		}
		profiles = append(profiles, p)
	}
	return profiles
}

// runAgentCommand runs osmo agent <cli> [session] [-- words], which talks to
// an agent CLI described by a profile through the reader. handled is false
// when the first argument is not agent.
func runAgentCommand(args []string, stdout, stderr io.Writer, env environment) (code int, handled bool) {
	if len(args) == 0 || args[0] != "agent" {
		return 0, false
	}
	args = args[1:]
	var extra []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, extra = args[:i], args[i+1:]
	}
	var words []string
	speed := false
	for _, a := range args {
		switch {
		case a == "--help" || a == "-h":
			usage(stdout)
			return 0, true
		case a == "--speed":
			speed = true
		case a == "--no-config":
			env.noConfig = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "osmo: agent: unknown flag %s\n", a)
			usage(stderr)
			return 2, true
		default:
			words = append(words, a)
		}
	}
	if len(words) == 0 || len(words) > 2 {
		fmt.Fprintln(stderr, "osmo: agent: want: osmo agent <cli> [session|latest] [-- words for the cli]")
		usage(stderr)
		return 2, true
	}
	cfg := config.Default()
	if !env.noConfig {
		var err error
		if cfg, err = loadConfig(env); err != nil {
			fmt.Fprintf(stderr, "osmo: %v\n", err)
			return 1, true
		}
	}
	code, err := runAgent(words, extra, speed, cfg, stderr, env)
	if err != nil {
		fmt.Fprintf(stderr, "osmo: agent: %v\n", err)
		return 1, true
	}
	return code, true
}

func runAgent(words, extra []string, speed bool, cfg config.Config, stderr io.Writer, env environment) (int, error) {
	profiles := agentProfiles(cfg)
	i := slices.IndexFunc(profiles, func(p converse.Profile) bool { return p.Name == words[0] })
	if i < 0 {
		names := make([]string, len(profiles))
		for j, p := range profiles {
			names[j] = p.Name
		}
		return 0, fmt.Errorf("unknown agent %s: want one of %s", words[0], strings.Join(names, ", "))
	}
	profile := profiles[i]

	var session converse.Session
	if len(words) == 2 {
		session.ID = words[1]
		// A profile that cannot find sessions still resumes the id it is given.
		if profile.Transcripts != "" || session.ID == "latest" {
			home, err := agentHome(env)
			if err != nil {
				return 0, err
			}
			if session, err = profile.FindSession(words[1], home.dir, home.cwd); err != nil {
				return 0, err
			}
		}
	}
	argv, err := profile.Argv(session.ID, extra)
	if err != nil {
		return 0, err
	}
	if !commandExists("agent", argv[0], stderr, env) {
		return 1, nil
	}

	command := "exec " + shellJoin(argv)
	var adapter converse.Adapter
	switch profile.Protocol {
	case converse.ProtocolStreamJSON:
		log := env.followLog()
		opts := converse.StreamOptions{Log: log, Thinking: cfg.FollowShow == "all", OnInfo: env.saveSessionInfo(log)}
		if session.Path != "" {
			if opts.Preload, err = preloadSession(session.Path, profile.Format, cfg, env); err != nil {
				return 0, err
			}
		}
		adapter, err = converse.NewStreamJSON(command, env.startAgent(), env.agentClock(), opts)
	case converse.ProtocolLines:
		adapter, err = converse.NewLines(command, env.startAgent(), env.agentClock())
	case converse.ProtocolAdapter:
		adapter, err = converse.NewPiped(shellJoin(argv)+" | "+profile.Adapter, env.startAgent(), env.agentClock())
	}
	if err != nil {
		return 0, err
	}
	hint := ""
	if session.ID != "" {
		hint = resumeHint
	}
	return openConversation("agent", hint, adapter, source{kind: followStream}, cfg, speed, stderr, env), nil
}

type agentLocation struct{ dir, cwd string }

// agentHome is where the sessions are looked for: the home directory and the
// folder osmo was started in.
func agentHome(env environment) (agentLocation, error) {
	if env.home == nil || env.getwd == nil {
		return agentLocation{}, errors.New("no home directory or current folder to look for sessions in")
	}
	home, err := env.home()
	if err != nil {
		return agentLocation{}, fmt.Errorf("home directory: %w", err)
	}
	cwd, err := env.getwd()
	if err != nil {
		return agentLocation{}, fmt.Errorf("current folder: %w", err)
	}
	return agentLocation{dir: home, cwd: cwd}, nil
}

// preloadSession reads the session file at path in the profile's format as the
// conversation shown before the agent speaks.
func preloadSession(path, format string, cfg config.Config, env environment) (string, error) {
	opts, err := conversationOptions(cfg, env)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(opts.Adapters, func(a convo.Adapter) bool { return a.Name == format })
	if i < 0 {
		return "", fmt.Errorf("format %s: not claude-code or an adapter in the config", format)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open session: %w", err)
	}
	defer f.Close()
	return converse.PreloadTranscript(f, opts.Adapters[i])
}

// followProfileSession turns osmo --follow <profile> [session] into following
// that session's file, read in the profile's format unless --format says
// otherwise. A path that exists is a path, whatever it is called.
func followProfileSession(opts *options, cfg config.Config, env *environment) error {
	if _, err := os.Stat(opts.path); err == nil {
		return noSecondWord(opts)
	}
	profiles := agentProfiles(cfg)
	i := slices.IndexFunc(profiles, func(p converse.Profile) bool { return p.Name == opts.path })
	if i < 0 {
		return noSecondWord(opts)
	}
	profile := profiles[i]
	where, err := agentHome(*env)
	if err != nil {
		return err
	}
	ref := opts.session
	if ref == "" {
		ref = "latest"
	}
	session, err := profile.FindSession(ref, where.dir, where.cwd)
	if err != nil {
		return err
	}
	opts.path, opts.session = session.Path, ""
	if env.format == "" {
		env.format = profile.Format
	}
	return nil
}

func noSecondWord(opts *options) error {
	if opts.session != "" {
		return fmt.Errorf("--follow takes one path: %s is not an agent profile, so %s has no meaning", opts.path, opts.session)
	}
	return nil
}
