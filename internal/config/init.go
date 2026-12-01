package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrExists is returned by Init when the file is already there. Init never
// overwrites: the file may hold a person's edits.
var ErrExists = errors.New("config file already exists")

const templateHead = `// osmo configuration. This file is JSON with comments: // and /* */ work.
// Every setting is shown at its default; delete a line to get the default
// again. Check the file with: osmo config check
`

// templateKeys is shown, not active: the defaults are the home preset with no
// changes, which is what leaving the section out means.
const templateKeys = `
  // Keys. preset is home, lefty, thumb or vim. bind gives an action the keys
  // it has, in place of the preset's; an empty list unbinds it. A key that two
  // actions share, or that starts a longer one, is refused.
  // osmo keys shows what is in use.
  // "keys": { "preset": "home", "bind": { "play_pause": ["space", "p"] } },
`

// templateFollow is shown, not active: leaving the section out means the
// default patterns.
const templateFollow = `
  // Follow mode (osmo --follow). Add "patterns" to the follow section below:
  // a turn that does not say whether it needs a decision is marked ? when its
  // text matches one of these regular expressions; an empty list turns the
  // guess off. What a turn says itself always wins, and turns by user are never
  // guessed.
  // "patterns": ["\\?\\s*$", "(?i)\\bshall i\\b"]
  //
  // Who spoke: "names" gives the name to show for a role when the conversation
  // does not name its speaker; osmo never guesses the name of the person. The
  // speaker is read as "from: <name>" at the start of a turn, or with
  // follow.speaker "label" shown above the word.
  // "names": { "user": "alex", "agent": "claude" }
  //
  // When each turn was said: "timestamps" "off" hides it in the tree and the
  // reader pane; the default is "on". A turn with no known time shows none.
  // "timestamps": "off",
  //
  // Replying: the reply key adds a turn to a followed conversation file
  // with this role; osmo --role beats it. Set it when the person in the
  // file is not "user".
  // "reply": { "role": "charles" },
  //
  // Other tools' transcripts, one entry per tool, used with osmo --format name:
  // the dotted paths of the fields of each JSON line, and which values of the
  // role mean user and agent.
  // "adapters": { "mytool": { "role": "who", "text": "message.body", "id": "n",
  //   "tool": "call.name", "user": ["human"], "agent": ["bot"] } },
`

// templateNamed is shown, not active, like templateKeys.
const templateNamed = `
  // Layouts and themes saved by name with :w -l -n name and :w -c -n name. A
  // layout is a preset and the panes shown with it: tree, stats, keys. A theme
  // is color roles, as in colors; a role left out keeps its default.
  // "layouts": { "work": { "preset": "guided", "panes": ["tree", "keys"] } },
  // "themes": { "night": { "pivot": 33 } },
`

func groupHead(group string) string {
	switch group {
	case colorsGroup:
		return "Colors as 256-color numbers, 0 to 255. osmo colors shows them."
	case followGroup:
		return "Follow mode (osmo --follow)."
	case replyGroup:
		return "Replying to a turn in a followed conversation."
	case labelsGroup:
		return "Labels on ? marks. Nothing is kept unless you give one."
	}
	return "What the reader does when it comes to each kind of block."
}

// Template is the text osmo init writes: every option at its default, each with
// a comment saying what it does.
func Template() string {
	cfg := Default()
	var b strings.Builder
	b.WriteString(templateHead + "{" + templateKeys + templateFollow + templateNamed)
	group := ""
	for i, o := range options {
		g, leaf, nested := strings.Cut(o.key, ".")
		indent := "  "
		if !nested {
			leaf = o.key
		}
		if g != group && nested {
			if group != "" {
				b.WriteString("  },\n")
			}
			b.WriteString("\n  // " + groupHead(g) + "\n  \"" + g + "\": {")
			group = g
		}
		if nested {
			indent = "    "
		}
		b.WriteString("\n")
		line := indent + "//"
		for _, w := range strings.Fields(o.doc) {
			if len(line)+1+len(w) > 78 {
				b.WriteString(line + "\n")
				line = indent + "//"
			}
			line += " " + w
		}
		b.WriteString(line + "\n")
		value, _ := json.Marshal(o.ptr(&cfg))
		fmt.Fprintf(&b, "%s%q: %s", indent, leaf, value)
		if i < len(options)-1 && (!nested || strings.HasPrefix(options[i+1].key, g+".")) {
			b.WriteString(",")
		}
		if i < len(options)-1 {
			b.WriteString("\n")
		}
	}
	b.WriteString("\n  }\n}\n")
	return b.String()
}

// Init writes the template at path, creating the directory. It publishes the
// file with a hard link of a finished temporary file, so a reader never sees a
// half-written config and a file that appeared in the meantime is never
// replaced. Where links are not supported it falls back to creating the file
// exclusively.
func Init(path string) error { return initFile(path, Template(), osFiles()) }

// files is the part of the file system initFile and saveTo fail in tests.
type files struct {
	link   func(oldname, newname string) error
	sync   func(*os.File) error
	rename func(oldpath, newpath string) error
}

func osFiles() files {
	return files{link: os.Link, sync: (*os.File).Sync, rename: os.Rename}
}

func initFile(path, text string, fsys files) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s: %w", path, ErrExists)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("init config %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(dir, ".osmo-save-*.tmp")
	if err != nil {
		return fmt.Errorf("init config %s: %w", path, err)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(text)
	if err == nil {
		err = fsys.sync(tmp)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err != nil {
		return fmt.Errorf("init config %s: %w", path, err)
	}
	switch err := fsys.link(tmp.Name(), path); {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("%s: %w", path, ErrExists)
	default:
		// Not atomic, unlike the link: a crash mid-write leaves a partial file
		// that init then refuses to replace. Only reached where links fail.
		linkErr := err
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s: %w", path, ErrExists)
		}
		if err != nil {
			return fmt.Errorf("init config %s: %w", path, errors.Join(linkErr, err))
		}
		_, err = f.WriteString(text)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path)
			return fmt.Errorf("init config %s: %w", path, err)
		}
		return nil
	}
}
