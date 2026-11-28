package edit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Prepared is a draft on disk that is ready to be edited. Hosts that run the
// editor themselves (a Bubble Tea program handing over the terminal) use it
// directly; Run does everything for everyone else.
type Prepared struct {
	req     Request
	dir     string // removed by Close; empty when editing in place
	path    string
	head    []string
	initial string
	tmux    *tmuxServer // nil unless the editor opens in a tmux split or window
}

// Prepare writes the draft and finds the editor and, when the request
// allows it, the tmux server. The caller must Close it.
func Prepare(req Request) (*Prepared, error) {
	if req.Path != "" && (req.Context != "" || req.Text != "") {
		return nil, ErrContextWithPath
	}
	editor := req.editor()
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		return nil, ErrNoEditor
	}
	if _, err := exec.LookPath(fields[0]); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrNoEditor, fields[0])
	}
	p := &Prepared{req: req}
	if req.Path != "" {
		p.path = req.Path
		// A file that does not exist yet is created by the editor, as editors do.
		b, err := os.ReadFile(req.Path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", req.Path, err)
		}
		p.initial = string(b)
	} else {
		ext := req.Ext
		if ext == "" {
			ext = ".md"
		}
		comment := req.Comment
		if comment == "" {
			comment = commentFor(ext)
		}
		if req.Context != "" {
			p.head = strings.Split(strings.TrimRight(req.Context, "\n"), "\n")
			for i, l := range p.head {
				p.head[i] = comment + l
			}
			p.head = append(p.head, "")
		}
		p.initial = req.Text
		var err error
		if p.dir, p.path, err = writeDraft(ext, p.head, req.Text); err != nil {
			return nil, err
		}
	}
	if req.Placement != Replace {
		p.tmux = findTmux(req)
	}
	req.logger().Debug("edit prepared", "placement", req.Placement, "split", p.tmux != nil, "bytes", len(p.initial))
	return p, nil
}

// Close removes the draft. It is safe to call more than once.
func (p *Prepared) Close() {
	if p.dir != "" {
		os.RemoveAll(p.dir)
	}
}

// Split reports whether Run would open the editor in tmux, so that saves can
// be seen while it is open. When false the editor takes the terminal.
func (p *Prepared) Split() bool { return p.tmux != nil }

// Command is the editor as a command that takes the terminal. Run it, then
// pass its error to Finish.
func (p *Prepared) Command() *exec.Cmd { return p.command(context.Background()) }

func (p *Prepared) command(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "sh", "-c", p.req.editor()+` "$1"`, "osmo-edit", p.path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = p.req.Stdin, p.req.Stdout, p.req.Stderr
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}
	return cmd
}

// Run starts the editor, waits for it to close and reads the draft back.
func (p *Prepared) Run(ctx context.Context) (Result, error) {
	start := time.Now()
	done := make(chan struct{})
	var watching sync.WaitGroup
	if p.req.OnSave != nil {
		watching.Add(1)
		go func() {
			defer watching.Done()
			p.watch(done)
		}()
	}
	var runErr error
	if p.tmux != nil {
		runErr = p.tmux.run(ctx, p)
	} else {
		runErr = p.command(ctx).Run()
	}
	close(done)
	watching.Wait()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	res, err := p.Finish(runErr)
	p.req.logger().Debug("edit done", "duration", time.Since(start), "bytes", len(res.Text), "changed", res.Changed, "cancelled", res.Cancelled)
	return res, err
}

// errExitStatus is a non-zero exit seen through tmux, where there is no
// process to ask.
var errExitStatus = errors.New("editor exited non-zero")

// Finish turns the outcome of the editor into a Result. A non-zero exit is a
// cancel, not an error.
func (p *Prepared) Finish(runErr error) (Result, error) {
	var exit *exec.ExitError
	cancelled := errors.As(runErr, &exit) || errors.Is(runErr, errExitStatus)
	if runErr != nil && !cancelled {
		return Result{}, fmt.Errorf("run editor: %w", runErr)
	}
	res, err := p.read()
	if err != nil {
		return Result{}, err
	}
	res.Cancelled = cancelled || strings.TrimSpace(res.Text) == ""
	return res, nil
}

func (p *Prepared) read() (Result, error) {
	b, err := os.ReadFile(p.path)
	if err != nil && !(p.dir == "" && errors.Is(err, os.ErrNotExist)) {
		return Result{}, fmt.Errorf("read draft %s: %w", p.path, err)
	}
	text := stripHeader(string(b), p.head)
	return Result{Text: text, Changed: strings.TrimRight(text, "\r\n") != strings.TrimRight(p.initial, "\r\n")}, nil
}

// watch calls OnSave once a changed file has stayed the same for two ticks, so
// an editor that truncates and then writes is not read half-way, until done is
// closed. An empty draft is never reported: it is the state between an editor's
// truncate and write, and an emptied draft means cancel.
func (p *Prepared) watch(done <-chan struct{}) {
	last, _ := os.Stat(p.path) // nil while an in-place file does not exist yet
	var settling os.FileInfo
	var reported *string
	tick := time.NewTicker(p.req.poll())
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}
		fi, err := os.Stat(p.path)
		if err != nil || (last != nil && sameFile(fi, last)) {
			settling = nil
			continue
		}
		if settling == nil || !sameFile(fi, settling) {
			settling = fi
			continue
		}
		last, settling = fi, nil
		if res, err := p.read(); err == nil && strings.TrimSpace(res.Text) != "" && (reported == nil || *reported != res.Text) {
			reported = &res.Text
			p.req.OnSave(res)
		}
	}
}

func sameFile(a, b os.FileInfo) bool {
	return a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size()
}
