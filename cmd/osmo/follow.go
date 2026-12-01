package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

const (
	// followPoll is how often a followed file is looked at for new bytes.
	followPoll = 250 * time.Millisecond

	// followChunk is the most read from a file at once, so a file that grew a
	// lot is shown in steps and the screen stays responsive.
	followChunk = 1 << 20
)

// followSource is where followed bytes come from. Read returns what arrived
// since the last call; it may block until something does. reset says the
// source started over, so the bytes are from its beginning; ended says it is
// finished. A source that has nothing yet returns no bytes and false for both.
type followSource interface {
	Read() (chunk []byte, reset, ended bool, err error)
	Close()
}

// feed is the tui.Feed over a source: it keeps the Follower and hands the model
// each change. The model asks for one change at a time, so a feed has no
// goroutine of its own beyond what its source starts.
type feed struct {
	follower *convo.Follower
	source   followSource
	clock    timing.Clock
	log      *slog.Logger
	done     chan struct{}
	once     sync.Once
	show     chan convo.Show         // the latest request of SetShow, for Next to apply
	thinking converse.ThinkingToggle // the agent whose thinking follows the show setting, if any
}

// SetShow asks for more or less of an agent transcript to be read, from the
// next change on. It is called from the model's goroutine while Next may be
// waiting in another, so the follower is only touched by Next.
func (f *feed) SetShow(show string) {
	if f.thinking != nil {
		f.thinking.ShowThinking(show == "all")
	}
	select {
	case <-f.show: // the request nobody has read yet is out of date
	default:
	}
	f.show <- parseShow(show)
}

func parseSpeaker(s string) convo.Speaker {
	switch s {
	case "words":
		return convo.SpeakerWords
	case "label":
		return convo.SpeakerLabel
	}
	return convo.SpeakerOff
}

func parseShow(s string) convo.Show {
	switch s {
	case "tools":
		return convo.ShowTools
	case "all":
		return convo.ShowAll
	}
	return convo.ShowText
}

// Next waits for the conversation to change. After Close it returns a message
// that ends following.
func (f *feed) Next() tui.FollowMsg {
	reshaped := false
	for {
		select {
		case <-f.done:
			return tui.FollowMsg{Ended: true}
		case s := <-f.show:
			f.follower.SetShow(s)
			reshaped = true
		default:
		}
		chunk, reset, ended, err := f.source.Read()
		start := time.Now() // a timing for the log only; nothing depends on it
		if reset {
			f.follower.Reset()
		}
		switched := ""
		if s, ok := f.source.(interface{ Switched() string }); ok {
			switched = s.Switched()
		}
		if err == nil && len(chunk) > 0 {
			err = f.follower.Write(chunk)
		}
		if err == nil && ended {
			err = f.follower.Close()
		}
		changed := reset || reshaped || len(chunk) > 0 || ended || err != nil
		if !changed {
			timer := f.clock.NewTimer(followPoll)
			select {
			case <-timer.C():
			case s := <-f.show:
				timer.Stop()
				f.follower.SetShow(s)
				reshaped = true
			case <-f.done:
				timer.Stop()
			}
			continue
		}
		res := f.follower.Result()
		f.log.Debug("follow change", "bytes", len(chunk), "reset", reset, "reshaped", reshaped, "switched", switched != "", "ended", ended, "failed", err != nil,
			"turns", len(res.Turns()), "words", res.Doc().WordCount(), "adapter", res.Adapter(), "skipped", res.Skipped(), "problems", len(res.Problems()), "took", time.Since(start))
		if err != nil {
			err = fmt.Errorf("follow: %w", err)
		}
		return tui.FollowMsg{Result: res, Reset: reset, Reshaped: reshaped, Switched: switched, Ended: ended, Err: err}
	}
}

// Close stops the feed and its source. A source blocked in a read ends when
// that read returns.
func (f *feed) Close() {
	f.once.Do(func() {
		close(f.done)
		f.source.Close()
	})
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
	opts := convo.Options{Adapters: adapters, Show: parseShow(cfg.FollowShow), Speaker: parseSpeaker(cfg.FollowSpeaker), Names: cfg.FollowNames(), Patterns: patterns}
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
func openFollow(src source, cfg config.Config, env environment) (*convo.Result, *feed, error) {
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
	f := &feed{follower: follower, clock: clock, log: env.followLog(), done: make(chan struct{}), show: make(chan convo.Show, 1)}
	if src.kind == followStdin || src.kind == followStream {
		stream := env.stdin
		if src.kind == followStream {
			stream = env.converse.adapter.Input().Reader
			f.thinking, _ = env.converse.adapter.(converse.ThinkingToggle)
		}
		if stream == nil {
			return nil, nil, errors.New("no standard input")
		}
		f.source = newReaderSource(stream, f.done)
		f.follower.Receive(clock.Now)
		return f.follower.Result(), f, nil
	}
	if src.kind == followFolder {
		if f.source, err = openDirSource(src.path); err != nil {
			return nil, nil, err
		}
	} else if f.source, err = openTail(src.path); err != nil {
		return nil, nil, err
	}
	for {
		chunk, _, _, err := f.source.Read()
		if err != nil {
			f.source.Close()
			return nil, nil, err
		}
		if len(chunk) == 0 {
			break
		}
		if err := f.follower.Write(chunk); err != nil {
			f.source.Close()
			return nil, nil, fmt.Errorf("read %s: %w", src.path, err)
		}
	}
	// What the file holds now was said earlier, at a time osmo does not know.
	f.follower.Receive(clock.Now)
	return f.follower.Result(), f, nil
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

// tail is a followed file. It notices a file that was cut short or replaced.
type tail struct {
	path string
	file *os.File
	info fs.FileInfo
	off  int64
}

func openTail(path string) (*tail, error) {
	f, err := doc.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	return &tail{path: path, file: f, info: info}, nil
}

// Read returns the next bytes of the file. A path that cannot be looked at for
// a moment, as while a log is being rotated, is waited out.
func (t *tail) Read() ([]byte, bool, bool, error) {
	now, err := os.Stat(t.path)
	switch {
	case err == nil && !os.SameFile(t.info, now):
		// Finish the old file first: its last lines may not have been read.
		if chunk, err := t.readMore(); err != nil || len(chunk) > 0 {
			return chunk, false, false, err
		}
		next, err := openTail(t.path)
		if err != nil {
			return nil, false, false, nil
		}
		t.file.Close()
		*t = *next
		chunk, err := t.readMore()
		return chunk, true, false, err
	case err == nil && now.Size() < t.off:
		t.off = 0
		t.info = now
		chunk, err := t.readMore()
		return chunk, true, false, err
	}
	chunk, err := t.readMore()
	return chunk, false, false, err
}

func (t *tail) readMore() ([]byte, error) {
	info, err := t.file.Stat()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", t.path, err)
	}
	if info.Size() <= t.off {
		return nil, nil
	}
	buf := make([]byte, min(info.Size()-t.off, followChunk))
	n, err := t.file.ReadAt(buf, t.off)
	t.off += int64(n)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read %s: %w", t.path, err)
	}
	return buf[:n], nil
}

func (t *tail) Close() { t.file.Close() }

// readerSource follows a stream such as a pipe. One goroutine reads it, owned
// by the source and ended when the stream ends or, after Close, at its next
// read: a read blocked on a quiet pipe cannot be interrupted.
type readerSource struct {
	chunks chan readChunk
	done   <-chan struct{}
}

type readChunk struct {
	data []byte
	err  error // io.EOF when the stream ended
}

func newReaderSource(r io.Reader, done <-chan struct{}) *readerSource {
	s := &readerSource{chunks: make(chan readChunk), done: done}
	go func() {
		defer close(s.chunks)
		for {
			buf := make([]byte, 32<<10)
			n, err := r.Read(buf)
			if n > 0 || err != nil {
				select {
				case s.chunks <- readChunk{buf[:n], err}:
				case <-done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return s
}

// Read blocks until the stream has bytes, then takes what else is ready.
func (s *readerSource) Read() ([]byte, bool, bool, error) {
	var data []byte
	for {
		var c readChunk
		var ok bool
		if len(data) == 0 {
			select {
			case c, ok = <-s.chunks:
			case <-s.done:
				return nil, false, true, nil
			}
		} else {
			select {
			case c, ok = <-s.chunks:
			default:
				return data, false, false, nil
			}
		}
		switch {
		case !ok:
			return data, false, true, nil
		case c.err == io.EOF:
			return append(data, c.data...), false, true, nil
		case c.err != nil:
			return data, false, false, fmt.Errorf("read standard input: %w", c.err)
		}
		data = append(data, c.data...)
	}
}

func (s *readerSource) Close() {}
