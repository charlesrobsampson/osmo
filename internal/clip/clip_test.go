package clip

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestEncodeGolden(t *testing.T) {
	got, err := Encode("hello")
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x1b]52;c;aGVsbG8=\x1b\\"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestEncodeNonASCII(t *testing.T) {
	in := "héllo ✓ 日本語 🙂"
	got, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	if dec := decode(t, got); dec != in {
		t.Fatalf("decoded %q want %q", dec, in)
	}
}

func TestEncodeEmpty(t *testing.T) {
	got, err := Encode("")
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x1b]52;c;\x1b\\"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestEncodeLimit(t *testing.T) {
	maxRaw := MaxOSC52 / 4 * 3
	if _, err := Encode(strings.Repeat("a", maxRaw)); err != nil {
		t.Fatalf("exact limit: %v", err)
	}
	if _, err := Encode(strings.Repeat("a", maxRaw+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over limit: got %v want ErrTooLarge", err)
	}
}

func TestWrapTmux(t *testing.T) {
	got := WrapTmux("\x1b]52;c;QQ==\x1b\\")
	want := "\x1bPtmux;\x1b\x1b]52;c;QQ==\x1b\x1b\\\x1b\\"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// decode extracts and decodes the payload of one OSC 52 sequence.
func decode(t interface {
	Helper()
	Fatalf(string, ...any)
}, seq string) string {
	t.Helper()
	const pre, post = "\x1b]52;c;", "\x1b\\"
	if !strings.HasPrefix(seq, pre) || !strings.HasSuffix(seq, post) {
		t.Fatalf("not an OSC 52 sequence: %q", seq)
	}
	b, err := base64.StdEncoding.DecodeString(seq[len(pre) : len(seq)-len(post)])
	if err != nil {
		t.Fatalf("%v", err)
	}
	return string(b)
}

// fake records calls and lets tests choose which commands exist and fail.
type fake struct {
	have  map[string]bool
	fail  map[string]bool
	calls []string
	stdin map[string][]byte
	args  map[string][]string
}

func newFake(have ...string) *fake {
	f := &fake{have: map[string]bool{}, fail: map[string]bool{}, stdin: map[string][]byte{}, args: map[string][]string{}}
	for _, h := range have {
		f.have[h] = true
	}
	return f
}

func (f *fake) copier(env map[string]string, out *bytes.Buffer) *Copier {
	c := &Copier{
		Getenv: func(k string) string { return env[k] },
		LookPath: func(n string) (string, error) {
			if f.have[n] {
				return "/bin/" + n, nil
			}
			return "", exec.ErrNotFound
		},
		Run: func(name string, args []string, stdin []byte) error {
			f.calls = append(f.calls, name)
			f.stdin[name] = append([]byte(nil), stdin...)
			f.args[name] = args
			if f.fail[name] {
				return errors.New("boom")
			}
			return nil
		},
	}
	if out != nil {
		c.Out = out
	}
	return c
}

func TestOrder(t *testing.T) {
	cases := []struct {
		name   string
		env    map[string]string
		have   []string
		fail   []string
		tty    bool
		text   string
		want   Method
		wantEr error
		calls  []string
	}{
		{name: "osc52 first", tty: true, have: []string{"pbcopy"}, text: "x", want: OSC52},
		{name: "no tty uses pbcopy", have: []string{"pbcopy", "xclip"}, text: "x", want: Pbcopy, calls: []string{"pbcopy"}},
		{name: "wl-copy before xclip", have: []string{"wl-copy", "xclip"}, text: "x", want: WlCopy, calls: []string{"wl-copy"}},
		{name: "xclip", have: []string{"xclip"}, text: "x", want: Xclip, calls: []string{"xclip"}},
		{name: "failure falls through", have: []string{"pbcopy", "wl-copy", "xclip"}, fail: []string{"pbcopy", "wl-copy"}, text: "x", want: Xclip, calls: []string{"pbcopy", "wl-copy", "xclip"}},
		{name: "dumb term skips osc52", env: map[string]string{"TERM": "dumb"}, tty: true, have: []string{"xclip"}, text: "x", want: Xclip, calls: []string{"xclip"}},
		{name: "termux before osc52", env: map[string]string{"TERMUX_VERSION": "0.118"}, tty: true, have: []string{"termux-clipboard-set"}, text: "x", want: Termux, calls: []string{"termux-clipboard-set"}},
		{name: "termux falls back to osc52", env: map[string]string{"TERMUX_VERSION": "0.118"}, tty: true, text: "x", want: OSC52},
		{name: "oversize skips osc52", tty: true, have: []string{"xclip"}, text: strings.Repeat("a", MaxOSC52), want: Xclip, calls: []string{"xclip"}},
		{name: "oversize no command", tty: true, text: strings.Repeat("a", MaxOSC52), wantEr: ErrTooLarge},
		{name: "nothing works", text: "x", wantEr: ErrNoMethod},
		{name: "all commands fail", have: []string{"pbcopy"}, fail: []string{"pbcopy"}, text: "x", wantEr: ErrNoMethod, calls: []string{"pbcopy"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(c.have...)
			for _, n := range c.fail {
				f.fail[n] = true
			}
			var out *bytes.Buffer
			if c.tty {
				out = &bytes.Buffer{}
			}
			cp := f.copier(c.env, out)
			got, err := cp.Copy(c.text)
			if c.wantEr != nil {
				if !errors.Is(err, c.wantEr) {
					t.Fatalf("err %v want %v", err, c.wantEr)
				}
			} else if err != nil || got != c.want {
				t.Fatalf("got %q, %v want %q", got, err, c.want)
			}
			if strings.Join(f.calls, ",") != strings.Join(c.calls, ",") {
				t.Fatalf("calls %v want %v", f.calls, c.calls)
			}
			if got == OSC52 && out.Len() == 0 {
				t.Fatal("osc52 reported but nothing written")
			}
		})
	}
}

func TestXclipArgs(t *testing.T) {
	f := newFake("xclip")
	if _, err := f.copier(nil, nil).Copy("x"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.args["xclip"], " "); got != "-selection clipboard" {
		t.Fatalf("args %q", got)
	}
}

func TestTmuxWraps(t *testing.T) {
	out := &bytes.Buffer{}
	cp := newFake().copier(map[string]string{"TMUX": "/tmp/tmux,1,0"}, out)
	if m, err := cp.Copy("hi"); err != nil || m != OSC52 {
		t.Fatalf("%v %v", m, err)
	}
	inner, _ := Encode("hi")
	if out.String() != WrapTmux(inner) {
		t.Fatalf("got %q", out.String())
	}
}

func TestOSC52WriteErrorFallsThrough(t *testing.T) {
	f := newFake("pbcopy")
	cp := f.copier(nil, nil)
	cp.Out = errWriter{}
	if m, err := cp.Copy("x"); err != nil || m != Pbcopy {
		t.Fatalf("%v %v", m, err)
	}
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

// Property: copy never alters its input bytes, on any method, for any bytes
// (including invalid UTF-8, NULs and CR/LF).
func TestPropertyBytesUnchanged(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := string(rapid.SliceOfN(rapid.Byte(), 0, 4096).Draw(t, "in"))
		// OSC 52 path.
		out := &bytes.Buffer{}
		cp := newFake().copier(nil, out)
		m, err := cp.Copy(in)
		if err != nil || m != OSC52 {
			t.Fatalf("osc52: %v %v", m, err)
		}
		if got := decode(t, out.String()); got != in {
			t.Fatalf("osc52 altered input: %q -> %q", in, got)
		}
		// Command path.
		f := newFake("pbcopy")
		if m, err := f.copier(nil, nil).Copy(in); err != nil || m != Pbcopy {
			t.Fatalf("cmd: %v %v", m, err)
		}
		if !bytes.Equal(f.stdin["pbcopy"], []byte(in)) {
			t.Fatalf("command altered input: %q -> %q", in, f.stdin["pbcopy"])
		}
	})
}
