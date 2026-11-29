package converse

import (
	"fmt"
	"strings"
)

// Run runs a shell command with text on its standard input and waits for it.
type Run func(command, stdin string) error

type file struct {
	path, send string
	run        Run
}

// NewFile talks over a conversation file that some other program writes: the
// file is followed, and a reply is given to the send command on its standard
// input, which is what puts it in the file. The file is never written here,
// so whoever owns it keeps the turn ids.
func NewFile(path, send string, run Run) Adapter {
	return file{path: path, send: send, run: run}
}

func (f file) Input() Input { return Input{Path: f.path} }

func (f file) Check() error {
	if strings.TrimSpace(f.send) == "" {
		return ErrNoSend
	}
	return nil
}

func (f file) Send(text string) error {
	if err := f.Check(); err != nil {
		return err
	}
	if err := f.run(f.send, text); err != nil {
		return fmt.Errorf("send reply: %w", err)
	}
	return nil
}

func (f file) Close() error { return nil }
