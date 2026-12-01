package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/state"
)

const completeInit = `{"type":"system","subtype":"init","session_id":"s1","model":"opus","permissionMode":"default",` +
	`"slash_commands":["compact","review","doctor"],"skills":["pdf"],"tools":["Bash"],"terminal_slash_commands":["doctor"]}` + "\n"

const completeInfo = `{"session_id":"s1","slash_commands":["compact","review","doctor"],"skills":["pdf"],"terminal_slash_commands":["doctor"]}`

func complete(t *testing.T, stateDir, cwd string, args ...string) (code int, out, errOut string) {
	t.Helper()
	f := newFakeEnv(map[string]string{"NO_COLOR": "1"}, false)
	f.env.store = &state.Store{Dir: stateDir}
	f.env.getwd = func() (string, error) { return cwd, nil }
	var o, e bytes.Buffer
	code = runWith(append([]string{"complete"}, args...), &o, &e, f.env)
	return code, o.String(), e.String()
}

func TestCompleteFilesListsWhatCompletesThePrefix(t *testing.T) {
	cwd := t.TempDir()
	for _, p := range []string{"main.go", "src/app.go", "src/util/u.go", ".env"} {
		write2(t, filepath.Join(cwd, p), "x")
	}
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{"flag", []string{"--file", "sr"}, 0, "src/\n"},
		{"without a flag a plain prefix is a file", []string{"ma"}, 0, "main.go\n"},
		{"at sign kept", []string{"--file", "@src/"}, 0, "@src/app.go\n@src/util/\n"},
		{"empty prefix lists the folder", []string{"--file", ""}, 0, "main.go\nsrc/\n"},
		{"no argument is an empty prefix", []string{"--file"}, 0, "main.go\nsrc/\n"},
		{"nothing matches", []string{"--file", "zzz"}, 0, ""},
		{"both flags", []string{"--slash", "--file", "x"}, 2, ""},
		{"two prefixes", []string{"a", "b"}, 2, ""},
		{"unknown flag", []string{"--all"}, 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := complete(t, t.TempDir(), cwd, tt.args...)
			if code != tt.wantCode || out != tt.wantOut {
				t.Errorf("code %d, out %q, want %d, %q (stderr %q)", code, out, tt.wantCode, tt.wantOut, errOut)
			}
			if strings.Contains(out, "\x1b") {
				t.Errorf("output has color: %q", out)
			}
		})
	}
}

func TestCompleteSlashReadsWhatTheLastAgentSaid(t *testing.T) {
	stateDir := t.TempDir()
	tests := []struct {
		name, saved string // saved is the file's text; "-" for none
		args        []string
		wantCode    int
		wantOut     string
	}{
		{"before any agent has run", "-", []string{"--slash", "/c"}, 0, ""},
		{"commands and skills without terminal-only ones", completeInfo, []string{"--slash", "/"}, 0, "/compact\n/pdf\n/review\n"},
		{"slash first needs no flag", completeInfo, []string{"/re"}, 0, "/review\n"},
		{"terminal-only is not offered", completeInfo, []string{"--slash", "/doc"}, 0, ""},
		{"unreadable file", "{", []string{"--slash", "/"}, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(stateDir, sessionInfoFile)
			os.Remove(path)
			if tt.saved != "-" {
				write2(t, path, tt.saved)
			}
			code, out, errOut := complete(t, stateDir, t.TempDir(), tt.args...)
			if code != tt.wantCode || out != tt.wantOut {
				t.Errorf("code %d, out %q, want %d, %q (stderr %q)", code, out, tt.wantCode, tt.wantOut, errOut)
			}
		})
	}
}

func TestAgentRecordsWhatItCanDoForComplete(t *testing.T) {
	stateDir := t.TempDir()
	r := &streamRun{t: t, sub: "agent", state: stateDir}
	_, code := r.run([]string{"claude"}, func(d *driver, agent *pipeAgent) {
		go agent.say(completeInit + agentSays)
		d.until("the agent's words", has("Back again."))
	})
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	code, out, errOut := complete(t, stateDir, t.TempDir(), "/")
	if want := "/compact\n/pdf\n/review\n"; code != 0 || out != want {
		t.Errorf("code %d, out %q, want %q (stderr %q)", code, out, want, errOut)
	}
}

func TestSessionInfoThatCannotBeSavedLeavesNoTemp(t *testing.T) {
	tests := []struct {
		name   string
		target func(dir string) // makes the save fail, or nothing
		want   []string
	}{
		{"saved", func(string) {}, []string{sessionInfoFile}},
		{"rename fails", func(dir string) { os.Mkdir(filepath.Join(dir, sessionInfoFile), 0o700) }, []string{sessionInfoFile}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.target(dir)
			env := environment{store: &state.Store{Dir: dir}}
			env.saveSessionInfo(slog.New(slog.NewTextHandler(io.Discard, nil)))(converse.Info{SessionID: "s1"})
			entries, _ := os.ReadDir(dir)
			var got []string
			for _, e := range entries {
				got = append(got, e.Name())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("folder holds %v, want %v", got, tt.want)
			}
		})
	}
}
