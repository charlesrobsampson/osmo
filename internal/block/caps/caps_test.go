package caps

import (
	"bytes"
	"errors"
	"os"
	"testing"
	"time"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestDetectEnv(t *testing.T) {
	cases := []struct {
		name string
		env  func(string) string
		want Caps
	}{
		{"empty", env(), Caps{Color: ColorNone}},
		{"dumb", env("TERM", "dumb", "COLORTERM", "truecolor"), Caps{Color: ColorNone}},
		{"no color", env("TERM", "xterm-256color", "NO_COLOR", "1", "COLORTERM", "truecolor"), Caps{Color: ColorNone}},
		{"empty NO_COLOR ignored", env("TERM", "xterm-256color", "NO_COLOR", ""), Caps{Color: Color256}},
		{"linux console", env("TERM", "linux"), Caps{Color: Color16}},
		{"plain xterm", env("TERM", "xterm"), Caps{Color: Color16}},
		{"256", env("TERM", "screen-256color"), Caps{Color: Color256}},
		{"truecolor", env("TERM", "xterm-256color", "COLORTERM", "truecolor"), Caps{Color: ColorTrue}},
		{"24bit", env("TERM", "xterm", "COLORTERM", "24bit"), Caps{Color: ColorTrue}},
		{"kitty", env("TERM", "xterm-kitty", "KITTY_WINDOW_ID", "3"), Caps{Color: ColorTrue, KittyGraphics: true, KeyRelease: true}},
		{"kitty in tmux", env("TERM", "screen-256color", "KITTY_WINDOW_ID", "3", "TMUX", "/tmp/x,1,0"), Caps{Color: Color256}},
		{"kitty in screen", env("TERM", "screen", "KITTY_WINDOW_ID", "3", "STY", "123.pts"), Caps{Color: Color16}},
		{"wezterm", env("TERM", "xterm-256color", "TERM_PROGRAM", "WezTerm", "COLORTERM", "truecolor"), Caps{Color: ColorTrue, KittyGraphics: true, KeyRelease: true}},
		{"ghostty", env("TERM", "xterm-ghostty"), Caps{Color: ColorTrue, KittyGraphics: true, KeyRelease: true}},
		{"foot", env("TERM", "foot"), Caps{Color: ColorTrue, KeyRelease: true}},
		{"termux", env("TERM", "xterm-256color", "TERMUX_VERSION", "0.118"), Caps{Color: Color256}},
		{"termux ignores kitty vars", env("TERM", "xterm-256color", "TERMUX_VERSION", "0.118", "KITTY_WINDOW_ID", "1"), Caps{Color: Color256}},
		{"apple terminal", env("TERM", "xterm-256color", "TERM_PROGRAM", "Apple_Terminal"), Caps{Color: Color256}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DetectEnv(c.env); got != c.want {
				t.Fatalf("got %+v want %+v", got, c.want)
			}
		})
	}
}

// fakeTerm replays scripted reply chunks, then times out.
type fakeTerm struct {
	wrote  bytes.Buffer
	chunks []string
	noDL   bool
}

func (f *fakeTerm) Write(p []byte) (int, error) { return f.wrote.Write(p) }
func (f *fakeTerm) Read(p []byte) (int, error) {
	if len(f.chunks) == 0 {
		return 0, os.ErrDeadlineExceeded
	}
	n := copy(p, f.chunks[0])
	f.chunks = f.chunks[1:]
	return n, nil
}
func (f *fakeTerm) SetReadDeadline(time.Time) error {
	if f.noDL {
		return errors.New("unsupported")
	}
	return nil
}

const (
	gfxOK   = "\x1b_Gi=31;OK\x1b\\"
	gfxErr  = "\x1b_Gi=31;ENOTSUPPORTED:no\x1b\\"
	keysOK  = "\x1b[?0u"
	da1     = "\x1b[?62;4c"
	timeout = 50 * time.Millisecond
)

func TestProbe(t *testing.T) {
	cases := []struct {
		name   string
		chunks []string
		want   Result
	}{
		{"all", []string{gfxOK + keysOK + da1}, Result{Answered: true, Graphics: true, KeyRelease: true}},
		{"split reads", []string{"\x1b_Gi=31;", "OK\x1b\\\x1b[?0", "u\x1b[?62", ";4c"}, Result{Answered: true, Graphics: true, KeyRelease: true}},
		{"graphics only", []string{gfxOK + da1}, Result{Answered: true, Graphics: true}},
		{"keys only", []string{keysOK + da1}, Result{Answered: true, KeyRelease: true}},
		{"graphics refused", []string{gfxErr + da1}, Result{Answered: true}},
		{"da1 only", []string{da1}, Result{Answered: true}},
		{"garbage then da1", []string{"hello\x00\xff", da1}, Result{Answered: true}},
		{"silence", nil, Result{}},
		{"partial then silence", []string{gfxOK}, Result{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ft := &fakeTerm{chunks: c.chunks}
			got, err := Probe(ft, timeout)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("got %+v want %+v", got, c.want)
			}
			if !bytes.Contains(ft.wrote.Bytes(), []byte("\x1b_G")) || !bytes.HasSuffix(ft.wrote.Bytes(), []byte("\x1b[c")) {
				t.Fatalf("queries written: %q", ft.wrote.String())
			}
		})
	}
}

func TestProbeNeedsDeadline(t *testing.T) {
	ft := &fakeTerm{noDL: true, chunks: []string{da1}}
	if _, err := Probe(ft, timeout); err == nil {
		t.Fatal("want error when read deadlines are unsupported")
	}
	if ft.wrote.Len() != 0 {
		t.Fatalf("queries must not be sent without a deadline: %q", ft.wrote.String())
	}
}

func TestMerge(t *testing.T) {
	envCaps := Caps{Color: Color256, KittyGraphics: true, KeyRelease: true}
	cases := []struct {
		name string
		in   Caps
		r    Result
		want Caps
	}{
		{"silent terminal keeps env", envCaps, Result{}, envCaps},
		{"answer overrides env", envCaps, Result{Answered: true}, Caps{Color: Color256, Probed: true}},
		{"answer adds support", Caps{Color: Color16}, Result{Answered: true, Graphics: true, KeyRelease: true}, Caps{Color: Color16, KittyGraphics: true, KeyRelease: true, Probed: true}},
	}
	for _, c := range cases {
		if got := merge(c.in, c.r); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}

func TestShouldProbe(t *testing.T) {
	if shouldProbe(env("TERM", "dumb"), true) || shouldProbe(env(), true) {
		t.Fatal("dumb or unset TERM must not be probed")
	}
	if shouldProbe(env("TERM", "xterm"), false) {
		t.Fatal("non-tty must not be probed")
	}
	if !shouldProbe(env("TERM", "xterm-256color"), true) {
		t.Fatal("tty should be probed")
	}
}
