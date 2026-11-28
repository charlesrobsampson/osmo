package reader

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

const guide = "# One\n\nalpha beta gamma.\n\n## Two\n\ndelta epsilon zeta.\n\n# Three\n\neta theta.\n"

// fakeClock is the timing package's fake, shaped as the public Clock.
type fakeClock struct{ *timing.FakeClock }

func (c fakeClock) NewTimer(d time.Duration) Timer { return c.FakeClock.NewTimer(d) }

func newClock() fakeClock { return fakeClock{timing.NewFakeClock()} }

// memStore keeps positions in memory.
type memStore struct{ saved map[string]Position }

func (s *memStore) Load(key string, words int) (Position, bool) {
	p, ok := s.saved[key]
	p.Pos = min(p.Pos, words)
	return p, ok
}

func (s *memStore) Save(key string, p Position) error {
	if s.saved == nil {
		s.saved = map[string]Position{}
	}
	s.saved[key] = p
	return nil
}

// host is a program with a reader in a pane. It does what Bubble Tea does with
// commands: runs each one and hands the message it gives back to Update.
type host struct {
	t     *testing.T
	r     Model
	inbox chan tea.Msg
	seen  []tea.Msg // the reader's own messages, in order
	all   []tea.Msg // every message the host handled
	quits int       // tea.QuitMsg seen
}

func newHost(t *testing.T, r Model) *host {
	h := &host{t: t, r: r, inbox: make(chan tea.Msg, 256)}
	h.run(r.Init())
	return h
}

// run starts cmd; whatever it gives later arrives in the inbox.
func (h *host) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
			for i := range v.Len() {
				h.run(v.Index(i).Interface().(tea.Cmd))
			}
			return
		}
		h.inbox <- msg
	}()
}

func (h *host) send(msg tea.Msg) {
	h.t.Helper()
	h.all = append(h.all, msg)
	if _, ok := msg.(tea.QuitMsg); ok {
		h.quits++
	}
	switch msg.(type) {
	case DoneMsg, PositionMsg, HeadingMsg:
		h.seen = append(h.seen, msg)
	}
	r, cmd := h.r.Update(msg)
	h.r = r
	h.run(cmd)
}

// settle feeds the inbox to the reader until nothing more comes.
func (h *host) settle() {
	h.t.Helper()
	for {
		select {
		case msg := <-h.inbox:
			h.send(msg)
		case <-time.After(40 * time.Millisecond):
			return
		}
	}
}

func (h *host) press(s string) {
	h.t.Helper()
	for _, r := range s {
		switch r {
		case ' ':
			h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		case '\n':
			h.send(tea.KeyPressMsg{Code: tea.KeyEnter})
		default:
			h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	h.settle()
}

func (h *host) got(want any) []tea.Msg {
	var out []tea.Msg
	for _, m := range h.seen {
		if fmt.Sprintf("%T", m) == fmt.Sprintf("%T", want) {
			out = append(out, m)
		}
	}
	return out
}

func sized(t *testing.T, o Options, text string) Model {
	t.Helper()
	o.Markdown = true
	r, err := FromString(text, o)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSize(40, 10)
	return r
}

func typeName(msg tea.Msg) string { return fmt.Sprintf("%T", msg) }

// captureStdout returns what f writes to os.Stdout. Not for parallel tests.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = pw
	defer func() { os.Stdout = orig }()
	f()
	pw.Close()
	out, err := io.ReadAll(pr)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// waitTimer returns when the reader has a timer waiting on the clock.
func waitTimer(t *testing.T, clk fakeClock) {
	t.Helper()
	for range 200 {
		if len(clk.Pending()) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the reader never waited on the clock")
}
