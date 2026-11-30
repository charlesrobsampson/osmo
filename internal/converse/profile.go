package converse

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Protocol is how a profile's command is spoken to.
type Protocol string

const (
	// ProtocolStreamJSON is Claude Code's stream-json form (see NewStreamJSON).
	ProtocolStreamJSON Protocol = "stream-json"
	// ProtocolLines is one line per answer and per reply (see NewLines).
	ProtocolLines Protocol = "lines"
	// ProtocolAdapter pipes the command's output through the profile's adapter
	// command, which writes the conversation in the plain text form.
	ProtocolAdapter Protocol = "adapter"
)

// SessionToken is replaced with the session id in a profile's Resume words.
const SessionToken = "{session}"

// Profile says how to run and find the sessions of one agent CLI.
type Profile struct {
	Name    string
	Command []string // the program and its fixed flags
	Resume  []string // added to resume a session; SessionToken stands for its id
	Protocol
	Adapter string // for ProtocolAdapter: the command the output is piped through
	// Transcripts is the folder that holds the sessions of one project, as
	// {home} and {project} make it: {project} is the current folder's path with
	// every / and . turned into -. A session is the file <id>.jsonl in it.
	Transcripts string
	// Format is how a session file is read: the name of a conversation adapter.
	Format string
}

// Claude is the built-in profile of Claude Code.
func Claude() Profile {
	return Profile{
		Name: "claude",
		Command: []string{"claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json",
			"--verbose", "--include-partial-messages", "--permission-prompt-tool", "stdio"},
		Resume:      []string{"--resume", SessionToken},
		Protocol:    ProtocolStreamJSON,
		Transcripts: "{home}/.claude/projects/{project}",
		Format:      "claude-code",
	}
}

// Validate says what is wrong with a profile, or returns nil.
func (p Profile) Validate() error {
	switch {
	case len(p.Command) == 0 || slices.Contains(p.Command, ""):
		return errors.New("command: want the program and its flags, none of them empty")
	case p.Protocol != ProtocolStreamJSON && p.Protocol != ProtocolLines && p.Protocol != ProtocolAdapter:
		return fmt.Errorf("protocol: want %s, %s or %s", ProtocolStreamJSON, ProtocolLines, ProtocolAdapter)
	case len(p.Resume) > 0 && !slices.Contains(p.Resume, SessionToken):
		return fmt.Errorf("resume: want a word that is %s, where the session id goes", SessionToken)
	case p.Protocol == ProtocolAdapter && p.Adapter == "":
		return errors.New("adapter: protocol adapter wants the command that converts the output")
	case p.Protocol != ProtocolAdapter && p.Adapter != "":
		return fmt.Errorf("adapter: only goes with protocol %s", ProtocolAdapter)
	case p.Transcripts != "" && p.Format == "":
		return errors.New("format: transcripts wants the format its sessions are read as")
	case p.Transcripts == "" && p.Format != "":
		return errors.New("transcripts: format wants the folder the sessions are in")
	}
	return nil
}

// Argv is the command line that runs the profile: the command, the resume words
// when there is a session, then the words the person gave after --.
func (p Profile) Argv(session string, extra []string) ([]string, error) {
	argv := slices.Clone(p.Command)
	if session != "" {
		if len(p.Resume) == 0 {
			return nil, fmt.Errorf("profile %s has no resume words, so it cannot continue a session", p.Name)
		}
		for _, w := range p.Resume {
			argv = append(argv, strings.ReplaceAll(w, SessionToken, session))
		}
	}
	return append(argv, extra...), nil
}

// Session is a session the profile found.
type Session struct {
	ID   string
	Path string
}

const sessionExt = ".jsonl"

// projectFolders are the names a project's folder may have for a working
// directory: with every / and . turned into - (what was seen), and with every
// character that is not a letter or digit turned into - (what Claude Code is
// believed to do, which differs for _, spaces and the like).
func projectFolders(cwd string) []string {
	seen := strings.NewReplacer("/", "-", ".", "-").Replace(cwd)
	all := strings.Map(func(r rune) rune {
		if r < 0x80 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, cwd)
	if all == seen {
		return []string{seen}
	}
	return []string{seen, all}
}

// FindSession finds a session of the project of cwd by id, or the newest one
// for ref "latest". A missing session says which folder was searched.
func (p Profile) FindSession(ref, home, cwd string) (Session, error) {
	if p.Transcripts == "" {
		return Session{}, fmt.Errorf("profile %s has no transcripts, so its sessions cannot be found", p.Name)
	}
	if ref == "" || strings.ContainsAny(ref, `/\`) || ref == "." || ref == ".." {
		return Session{}, fmt.Errorf("%q is not a session id", ref)
	}
	// The folder is the first name that exists; when none does, the error names the first.
	projects := filepath.Dir(strings.NewReplacer("{home}", home, "{project}", "x").Replace(p.Transcripts))
	template := ""
	for _, folder := range projectFolders(cwd) {
		dir := strings.NewReplacer("{home}", home, "{project}", folder).Replace(p.Transcripts)
		if template == "" {
			template = dir
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			template = dir
			break
		}
	}
	entries, err := os.ReadDir(template)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Session{}, fmt.Errorf("read %s: %w", template, err)
	}
	if ref != "latest" {
		path := filepath.Join(template, ref+sessionExt)
		if _, err := os.Stat(path); err == nil {
			return Session{ID: ref, Path: path}, nil
		}
		siblings, _ := os.ReadDir(projects)
		for _, e := range siblings {
			if _, err := os.Stat(filepath.Join(projects, e.Name(), ref+sessionExt)); err == nil {
				return Session{}, fmt.Errorf("session %s is in another folder's project (%s); run osmo from that folder", ref, e.Name())
			}
		}
		return Session{}, fmt.Errorf("no session %s in %s", ref, template)
	}
	var best Session
	var bestTime int64
	for _, e := range entries {
		info, err := e.Info()
		if e.IsDir() || !strings.HasSuffix(e.Name(), sessionExt) || err != nil || info.Size() == 0 {
			continue
		}
		if t := info.ModTime().UnixNano(); best.ID == "" || t > bestTime {
			best, bestTime = Session{ID: strings.TrimSuffix(e.Name(), sessionExt), Path: filepath.Join(template, e.Name())}, t
		}
	}
	if best.ID == "" {
		return Session{}, fmt.Errorf("no session in %s", template)
	}
	return best, nil
}
