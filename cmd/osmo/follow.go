package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/follow"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func parseSpeaker(s string) convo.Speaker {
	switch s {
	case "words":
		return convo.SpeakerWords
	case "label":
		return convo.SpeakerLabel
	}
	return convo.SpeakerOff
}

// conversationOptions is how the config and --format say a conversation is read.
func conversationOptions(cfg config.Config, env environment) (convo.Options, error) {
	var patterns []*regexp.Regexp
	for _, p := range cfg.FollowPatterns() {
		re, err := regexp.Compile(p)
		if err != nil {
			return convo.Options{}, fmt.Errorf("follow pattern %q: %w", p, err)
		}
		patterns = append(patterns, re)
	}
	adapters := []convo.Adapter{convo.ClaudeCode()}
	for _, m := range cfg.Mappings() {
		a, err := convo.NewMapping(m)
		if err != nil {
			return convo.Options{}, err
		}
		adapters = append(adapters, a)
	}
	opts := convo.Options{Adapters: adapters, Show: follow.ParseShow(cfg.FollowShow), Speaker: parseSpeaker(cfg.FollowSpeaker), Names: cfg.FollowNames(), Patterns: patterns}
	switch env.format {
	case "", "auto":
	case "text":
		opts.Format = convo.Text
	case "jsonl":
		opts.Format = convo.JSONL
	default:
		opts.Adapter = env.format
	}
	return opts, nil
}

// openFollow starts following the file or standard input src names. The
// conversation is what the file holds now; standard input starts empty and
// its text comes through the feed.
func openFollow(src source, cfg config.Config, env environment) (*convo.Result, *follow.Feed, error) {
	opts, err := conversationOptions(cfg, env)
	if err != nil {
		return nil, nil, err
	}
	follower, err := convo.NewFollowerWith(opts)
	if err != nil {
		names := []string{"auto", "text", "jsonl"}
		for _, a := range opts.Adapters {
			names = append(names, a.Name)
		}
		return nil, nil, fmt.Errorf("--format %s: want one of %s", env.format, strings.Join(names, ", "))
	}
	clock := env.clock
	if clock == nil {
		clock = timing.RealClock{}
	}
	var f *follow.Feed
	switch src.kind {
	case followStdin, followStream:
		stream := env.stdin
		if src.kind == followStream {
			stream = env.converse.adapter.Input().Reader
		}
		if stream == nil {
			return nil, nil, errors.New("no standard input")
		}
		f = follow.NewStream(follower, stream, clock, env.followLog())
		if src.kind == followStream {
			thinking, _ := env.converse.adapter.(converse.ThinkingToggle)
			f.SetThinking(thinking)
		}
	case followFolder:
		f, err = follow.NewFolder(follower, src.path, clock, env.followLog())
	default:
		f, err = follow.NewFile(follower, src.path, clock, env.followLog())
	}
	if err != nil {
		return nil, nil, err
	}
	return f.Result(), f, nil
}

// followLog is the logger for follow mode: on only when OSMO_LOG names a level,
// writing to a file in the state directory and never to the screen. It logs
// sizes, counts and durations, never text.
func (env environment) followLog() *slog.Logger {
	off := slog.New(slog.NewTextHandler(io.Discard, nil))
	level := env.getenv("OSMO_LOG")
	if level == "" || env.store == nil || env.store.Dir == "" {
		return off
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	if os.MkdirAll(env.store.Dir, 0o700) != nil {
		return off
	}
	file, err := os.OpenFile(env.store.Dir+string(os.PathSeparator)+"osmo.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return off
	}
	return slog.New(slog.NewTextHandler(file, &slog.HandlerOptions{Level: l}))
}
