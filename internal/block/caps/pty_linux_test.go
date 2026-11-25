package caps

import (
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/charlesrobsampson/osmo/internal/tty"
)

// openPty returns both ends of a new pseudo-terminal (Linux).
func openPty(t *testing.T) (master, slave *os.File, path string) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no /dev/ptmx:", err)
	}
	ioctl := func(req, arg uintptr) {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, m.Fd(), req, arg); e != 0 {
			t.Skip("pty ioctl:", e)
		}
	}
	var unlock int32
	ioctl(syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock)))
	var n uint32
	ioctl(syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n)))
	name := "/dev/pts/" + itoa(n)
	s, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { m.Close(); s.Close() })
	return m, s, name
}

func itoa(n uint32) string {
	if n == 0 {
		return "0"
	}
	var b [10]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}

// Probe against a real terminal device: the read deadline must work on a
// tty file, and the replies written by the "terminal" must be understood.
func TestProbeOnRealPty(t *testing.T) {
	if _, err := exec.LookPath("stty"); err != nil {
		t.Skip("no stty")
	}
	master, slave, path := openPty(t)
	if !tty.IsTerminal(slave) {
		t.Fatal("pty slave not recognized as a terminal")
	}
	// stty gets its own handle: passing slave to a child would make Go
	// switch it to blocking mode and drop its read deadline.
	h, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer h.Close()
	raw := exec.Command("stty", "raw", "-echo")
	raw.Stdin = h
	if err := raw.Run(); err != nil {
		t.Skip("stty:", err)
	}

	// Terminal side: wait for the queries, then answer.
	go func() {
		buf := make([]byte, 512)
		var got []byte
		for {
			n, err := master.Read(buf)
			got = append(got, buf[:n]...)
			if err != nil {
				return
			}
			if len(got) > 0 && got[len(got)-1] == 'c' { // DA1 query is last
				io.WriteString(master, gfxOK+keysOK+da1)
				return
			}
		}
	}()
	r, err := Probe(slave, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Result{Answered: true, Graphics: true, KeyRelease: true}); r != want {
		t.Fatalf("got %+v want %+v", r, want)
	}

	// A silent terminal times out instead of hanging.
	start := time.Now()
	r, err = Probe(slave, 100*time.Millisecond)
	if err != nil || r.Answered {
		t.Fatalf("silent: %+v %v", r, err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("probe did not honor its timeout")
	}
}
