package converse

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClaudeArgv(t *testing.T) {
	fixed := []string{"claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--permission-prompt-tool", "stdio"}
	tests := []struct {
		name    string
		session string
		extra   []string
		want    []string
	}{
		{"new session", "", nil, fixed},
		{"resume", "abc-1", nil, append(slices.Clone(fixed), "--resume", "abc-1")},
		{"words after the dashes come last", "abc-1", []string{"--model", "haiku"}, append(slices.Clone(fixed), "--resume", "abc-1", "--model", "haiku")},
		{"new session with words", "", []string{"--model", "haiku"}, append(slices.Clone(fixed), "--model", "haiku")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Claude().Argv(tt.session, tt.extra)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("Argv = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestArgvKeepsTheCallersSlices(t *testing.T) {
	p := Profile{Command: []string{"x"}, Resume: []string{"--r", "{session}"}}
	a, _ := p.Argv("1", []string{"e"})
	b, _ := p.Argv("2", nil)
	if !slices.Equal(a, []string{"x", "--r", "1", "e"}) || !slices.Equal(b, []string{"x", "--r", "2"}) {
		t.Errorf("got %q and %q", a, b)
	}
}

func TestProfileValidate(t *testing.T) {
	tests := []struct {
		name string
		p    Profile
		want string // part of the error; empty is valid
	}{
		{"claude", Claude(), ""},
		{"lines needs nothing more", Profile{Command: []string{"agent"}, Protocol: ProtocolLines}, ""},
		{"no command", Profile{Protocol: ProtocolLines}, "command"},
		{"empty command word", Profile{Command: []string{""}, Protocol: ProtocolLines}, "command"},
		{"unknown protocol", Profile{Command: []string{"a"}, Protocol: "smoke"}, "protocol"},
		{"no protocol", Profile{Command: []string{"a"}}, "protocol"},
		{"resume without the session", Profile{Command: []string{"a"}, Protocol: ProtocolLines, Resume: []string{"--resume"}}, "{session}"},
		{"adapter protocol without adapter", Profile{Command: []string{"a"}, Protocol: ProtocolAdapter}, "adapter"},
		{"adapter with a protocol that has no use for it", Profile{Command: []string{"a"}, Protocol: ProtocolLines, Adapter: "x"}, "adapter"},
		{"adapter protocol", Profile{Command: []string{"a"}, Protocol: ProtocolAdapter, Adapter: "conv"}, ""},
		{"transcripts without format", Profile{Command: []string{"a"}, Protocol: ProtocolLines, Transcripts: "{home}/t"}, "format"},
		{"format without transcripts", Profile{Command: []string{"a"}, Protocol: ProtocolLines, Format: "claude-code"}, "transcripts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.p.Validate()
			switch {
			case tt.want == "" && err != nil:
				t.Errorf("Validate = %v; want nil", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Errorf("Validate = %v; want it to name %q", err, tt.want)
			}
		})
	}
}

// project is a home with transcripts in the projects of two folders.
func project(t *testing.T) (home, cwd string) {
	t.Helper()
	home = t.TempDir()
	cwd = "/work/app.v2"
	write := func(folder, id string, age time.Duration) {
		dir := filepath.Join(home, ".claude", "projects", folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, id+".jsonl")
		if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("-work-app-v2", "old", 3*time.Hour)
	write("-work-app-v2", "new", time.Hour)
	write("-work-other", "elsewhere", time.Minute)
	return home, cwd
}

func TestFindSession(t *testing.T) {
	home, cwd := project(t)
	dir := filepath.Join(home, ".claude", "projects", "-work-app-v2")
	tests := []struct {
		name    string
		ref     string
		cwd     string
		id      string
		wantErr []string // parts the error says
	}{
		{"by id", "old", cwd, "old", nil},
		{"latest is the newest of this project, not of all", "latest", cwd, "new", nil},
		{"missing id names the folder searched", "nope", cwd, "", []string{"nope", dir}},
		{"id of another project says where it is", "elsewhere", cwd, "", []string{"elsewhere", "another folder", "-work-other"}},
		{"latest with no session in the project", "latest", "/work/empty", "", []string{"no session", filepath.Join(home, ".claude", "projects", "-work-empty")}},
		{"an id is not a path", "../-work-other/elsewhere", cwd, "", []string{"not a session id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Claude().FindSession(tt.ref, home, tt.cwd)
			for _, w := range tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), w) {
					t.Fatalf("FindSession error = %v; want it to say %q", err, w)
				}
			}
			if tt.wantErr == nil && (err != nil || s.ID != tt.id || s.Path != filepath.Join(dir, tt.id+".jsonl")) {
				t.Errorf("FindSession = %+v, %v; want id %s", s, err, tt.id)
			}
		})
	}
}

func TestFindSessionNeedsTranscripts(t *testing.T) {
	_, err := Profile{Command: []string{"a"}, Protocol: ProtocolLines}.FindSession("latest", "/h", "/c")
	if err == nil || !strings.Contains(err.Error(), "transcripts") {
		t.Errorf("error = %v; want it to say the profile has no transcripts", err)
	}
}

func TestFindSessionAcceptsEitherNamingOfTheFolder(t *testing.T) {
	tests := []struct {
		name   string
		cwd    string
		folder string // the project folder the session is in
	}{
		{"dots and slashes", "/work/app.v2", "-work-app-v2"},
		{"an underscore", "/work/my_proj", "-work-my-proj"},
		{"a space", "/work/My Project", "-work-My-Project"},
		{"non-ASCII", "/work/café", "-work-caf-"},
		{"underscore kept when that is what exists", "/work/my_proj", "-work-my_proj"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, ".claude", "projects", tt.folder)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "s1.jsonl"), []byte("{}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			s, err := Claude().FindSession("latest", home, tt.cwd)
			if err != nil || s.ID != "s1" {
				t.Errorf("FindSession = %+v, %v", s, err)
			}
		})
	}
}

func TestFindSessionTakesNoPatterns(t *testing.T) {
	home, cwd := project(t)
	for _, ref := range []string{"*", "[", "e*"} {
		_, err := Claude().FindSession(ref, home, cwd)
		if err == nil || strings.Contains(err.Error(), "another folder") || !strings.Contains(err.Error(), "no session") {
			t.Errorf("ref %q: error %v; want no session", ref, err)
		}
	}
}
