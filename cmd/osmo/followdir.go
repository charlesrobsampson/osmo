package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// transcriptExt is what a file in a followed folder must end with. Agents write
// their sessions as JSON lines.
const transcriptExt = ".jsonl"

// dirSource follows the newest transcript in a folder and moves to a file that
// appears after it: only a file not seen before counts, so two sessions that are
// both being written do not take turns.
type dirSource struct {
	dir      string
	tail     *tail // nil until the folder holds a transcript
	seen     map[string]bool
	next     string // a newer file to move to when the one followed has nothing more
	switched string
}

func openDirSource(dir string) (*dirSource, error) {
	d := &dirSource{dir: dir, seen: map[string]bool{}}
	newest, err := d.scan()
	if err != nil {
		return nil, err
	}
	if newest != "" {
		if d.tail, err = openTail(newest); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// scan returns the newest file not seen before, and marks every file as seen.
func (d *dirSource) scan() (string, error) {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", d.dir, err)
	}
	newest, newestTime := "", int64(0)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), transcriptExt) || d.seen[e.Name()] {
			continue
		}
		d.seen[e.Name()] = true
		info, err := e.Info()
		if err != nil {
			continue // removed since it was listed
		}
		if t := info.ModTime().UnixNano(); newest == "" || t > newestTime {
			newest, newestTime = filepath.Join(d.dir, e.Name()), t
		}
	}
	return newest, nil
}

// Read gives what the followed file has gained. When a newer file started, the
// rest of the old one comes first and then the new one from its start with reset.
func (d *dirSource) Read() ([]byte, bool, bool, error) {
	newest, err := d.scan()
	if err != nil {
		return nil, false, false, err
	}
	if newest != "" {
		d.next = newest
	}
	if d.tail != nil {
		if chunk, reset, _, err := d.tail.Read(); err != nil || len(chunk) > 0 || reset {
			return chunk, reset, false, err
		}
	}
	if d.next != "" {
		if next, err := openTail(d.next); err == nil {
			if d.tail != nil {
				d.tail.Close()
			}
			d.tail, d.switched, d.next = next, filepath.Base(d.next), ""
			chunk, _, _, err := d.tail.Read()
			return chunk, true, false, err
		}
	}
	return nil, false, false, nil
}

// Switched is the name of the file switched to since the last call, once.
func (d *dirSource) Switched() string {
	name := d.switched
	d.switched = ""
	return name
}

func (d *dirSource) Close() {
	if d.tail != nil {
		d.tail.Close()
	}
}
