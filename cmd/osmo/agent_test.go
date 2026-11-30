package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

func timeAgo(minutes int) time.Time { return time.Now().Add(-time.Duration(minutes) * time.Minute) }

const transcriptLines = `{"type":"user","uuid":"u1","sessionId":"s","message":{"role":"user","content":"Why is the cache big?"}}
{"type":"assistant","uuid":"a1","sessionId":"s","message":{"id":"m1","model":"claude-x","content":[{"type":"text","text":"It holds build output."}]}}
`

const agentSays = `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Back again.\n"}}}` + "\n"

// sessionHome is a home with two sessions of the project of /work/app and one of
// another project; it returns the home and the folder the project is of.
func sessionHome(t *testing.T) (home, cwd string) {
	t.Helper()
	home = t.TempDir()
	put := func(project, id string, age int) {
		dir := filepath.Join(home, ".claude", "projects", project)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, id+".jsonl")
		if err := os.WriteFile(path, []byte(transcriptLines), 0o644); err != nil {
			t.Fatal(err)
		}
		at := timeAgo(age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	put("-work-app", "old-id", 120)
	put("-work-app", "new-id", 60)
	put("-work-other", "far-id", 1)
	return home, "/work/app"
}

func TestAgentClaudeRunsTheCommandLineAndShowsTheSessionFirst(t *testing.T) {
	const fixed = `'claude' '-p' '--input-format' 'stream-json' '--output-format' 'stream-json' '--verbose' '--include-partial-messages' '--permission-prompt-tool' 'stdio'`
	tests := []struct {
		name        string
		args        []string
		wantCommand string
		wantShown   bool // the session's transcript is on the screen
	}{
		{"a new session", []string{"claude"}, "exec " + fixed, false},
		{"a session by id", []string{"claude", "old-id"}, "exec " + fixed + ` '--resume' 'old-id'`, true},
		{"the latest session of this folder", []string{"claude", "latest"}, "exec " + fixed + ` '--resume' 'new-id'`, true},
		{"words after the dashes", []string{"claude", "new-id", "--", "--model", "it's x"}, "exec " + fixed + ` '--resume' 'new-id' '--model' 'it'\''s x'`, true},
		{"words after the dashes in a new session", []string{"claude", "--", "--model", "haiku"}, "exec " + fixed + ` '--model' 'haiku'`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, cwd := sessionHome(t)
			r := &streamRun{t: t, sub: "agent", home: home, cwd: cwd}
			stderr, code := r.run(tt.args, func(d *driver, agent *pipeAgent) {
				go agent.say(agentSays)
				d.until("the agent's words", has(map[bool]string{true: "new turns", false: "Back again."}[tt.wantShown]))
				if got := strings.Contains(d.screen(), "Why is the cache big?"); got != tt.wantShown {
					t.Errorf("transcript shown = %v, want %v:\n%s", got, tt.wantShown, d.screen())
				}
			})
			if code != 0 {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
			if r.command != tt.wantCommand {
				t.Errorf("started\n%s\nwant\n%s", r.command, tt.wantCommand)
			}
		})
	}
}

func TestAgentSessionErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		cwd  string
		want []string
	}{
		{"missing id names the folder searched", []string{"claude", "nope"}, "/work/app", []string{"no session nope in", filepath.Join(".claude", "projects", "-work-app")}},
		{"an id of another project", []string{"claude", "far-id"}, "/work/app", []string{"far-id", "another folder's project", "-work-other"}},
		{"latest in a folder without sessions", []string{"claude", "latest"}, "/work/empty", []string{"no session in", "-work-empty"}},
		{"unknown cli", []string{"gemini"}, "/work/app", []string{"unknown agent gemini", "claude"}},
		{"no cli", nil, "/work/app", []string{"want: osmo agent"}},
		{"too many words", []string{"claude", "a", "b"}, "/work/app", []string{"want: osmo agent"}},
		{"a flag after the cli", []string{"claude", "--bogus"}, "/work/app", []string{"bogus"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, _ := sessionHome(t)
			r := &streamRun{t: t, sub: "agent", home: home, cwd: tt.cwd}
			stderr, code := r.run(tt.args, func(*driver, *pipeAgent) { t.Error("the reader started") })
			if code == 0 {
				t.Errorf("code 0, stderr %q", stderr)
			}
			for _, w := range tt.want {
				if !strings.Contains(stderr, w) {
					t.Errorf("stderr %q does not say %q", stderr, w)
				}
			}
			if r.command != "" {
				t.Errorf("the agent was started: %s", r.command)
			}
		})
	}
}

func TestAgentProfilesFromTheConfig(t *testing.T) {
	const profiles = `{"agent": {"profiles": {
		"bot":  {"command": ["bot", "--chat"], "resume": ["--continue", "{session}"], "protocol": "lines"},
		"conv": {"command": ["tool"], "protocol": "adapter", "adapter": "convert --x"},
		"claude": {"command": ["myclaude"], "protocol": "stream-json"}
	}}}`
	tests := []struct {
		name        string
		args        []string
		wantCommand string
		says        string
		wantShown   string
	}{
		{"lines", []string{"bot"}, "exec 'bot' '--chat'", "Hello there.\n", "Hello there."},
		{"lines with a session id it does not look up", []string{"bot", "s1"}, "exec 'bot' '--chat' '--continue' 's1'", "Hello there.\n", "Hello there."},
		{"adapter", []string{"conv"}, "'tool' | convert --x", "=== agent ===\nConverted.\n", "Converted."},
		{"the config replaces the built-in", []string{"claude"}, "exec 'myclaude'", agentSays, "Back again."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, cwd := sessionHome(t)
			r := &streamRun{t: t, sub: "agent", home: home, cwd: cwd, config: profiles}
			stderr, code := r.run(tt.args, func(d *driver, agent *pipeAgent) {
				go agent.say(tt.says)
				d.until("the agent's words", has(tt.wantShown))
			})
			if code != 0 {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
			if r.command != tt.wantCommand {
				t.Errorf("started %q, want %q", r.command, tt.wantCommand)
			}
		})
	}
}

func TestAgentLatestNeedsAProfileWithTranscripts(t *testing.T) {
	home, cwd := sessionHome(t)
	r := &streamRun{t: t, sub: "agent", home: home, cwd: cwd, config: `{"agent": {"profiles": {"bot": {"command": ["bot"], "protocol": "lines"}}}}`}
	stderr, code := r.run([]string{"bot", "latest"}, func(*driver, *pipeAgent) { t.Error("the reader started") })
	if code == 0 || !strings.Contains(stderr, "no transcripts") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func TestAgentSaysWhatToTryWhenAResumeFails(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\necho 'cannot resume' >&2\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	tests := []struct {
		name     string
		args     []string
		wantHint bool
	}{
		{"resuming", []string{"claude", "old-id"}, true},
		{"a new session", []string{"claude"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, cwd := sessionHome(t)
			r := &streamRun{t: t, sub: "agent", home: home, cwd: cwd, real: true}
			stderr, code := r.run(tt.args, func(d *driver, _ *pipeAgent) {
				d.until("the end of the stream", has("ended"))
			})
			if code != 0 {
				t.Fatalf("code %d", code)
			}
			if !strings.Contains(stderr, "the agent ended: exit status 3: cannot resume") {
				t.Errorf("stderr %q does not give the exit and what the agent wrote", stderr)
			}
			if got := strings.Contains(stderr, "close it first"); got != tt.wantHint {
				t.Errorf("hint = %v, want %v; stderr %q", got, tt.wantHint, stderr)
			}
		})
	}
}

func TestAgentSaysWhatToTryWhenAResumedLinesProfileFails(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "dead"), []byte("#!/bin/sh\necho 'session locked' >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const profile = `{"agent": {"profiles": {"dead": {"command": ["dead"], "resume": ["--resume", "{session}"], "protocol": "lines"}}}}`
	for _, tt := range []struct {
		args     []string
		wantHint bool
	}{{[]string{"dead", "abc"}, true}, {[]string{"dead"}, false}} {
		home, cwd := sessionHome(t)
		r := &streamRun{t: t, sub: "agent", home: home, cwd: cwd, real: true, config: profile}
		stderr, code := r.run(tt.args, func(d *driver, _ *pipeAgent) { d.until("the end", has("ended")) })
		if code != 0 || !strings.Contains(stderr, "the agent ended: exit status 3: session locked") || strings.Contains(stderr, "close it first") != tt.wantHint {
			t.Errorf("%v: code %d, stderr %q", tt.args, code, stderr)
		}
	}
}

func TestAgentCommandThatDoesNotExistIsRefused(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	home, cwd := sessionHome(t)
	r := &streamRun{t: t, sub: "agent", home: home, cwd: cwd, real: true}
	stderr, code := r.run([]string{"claude"}, func(*driver, *pipeAgent) { t.Error("the reader started") })
	if code != 1 || !strings.Contains(stderr, "claude: not found") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func TestConfigCheckNamesABadProfile(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "osmo", "config.json")
	write2(t, path, "{\n  \"agent\": {\n    \"profiles\": {\n      \"bot\": {\"command\": [\"bot\"], \"protocol\": \"smoke\"}\n    }\n  }\n}\n")
	code, _, stderr := runIn(t, home, nil, "config", "check")
	if code != 1 || !strings.Contains(stderr, path+":4: agent.profiles.bot.protocol: want stream-json, lines or adapter") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func TestAgentSpeedStartsInPivotMode(t *testing.T) {
	for _, speed := range []bool{false, true} {
		home, cwd := sessionHome(t)
		r := &streamRun{t: t, sub: "agent", home: home, cwd: cwd}
		args := []string{"claude"}
		if speed {
			args = append(args, "--speed")
		}
		stderr, code := r.run(args, func(d *driver, agent *pipeAgent) {
			go agent.say(agentSays)
			d.until("the speaker row", has("from:"))
			if !speed {
				d.until("the whole line", has("Back again."))
				return
			}
			if screen := d.screen(); strings.Contains(screen, "Back again.") || !strings.Contains(screen, "|") {
				t.Errorf("--speed did not start in pivot mode:\n%s", screen)
			}
		})
		if code != 0 {
			t.Fatalf("code %d, stderr %q", code, stderr)
		}
	}
}

// followRun runs osmo --follow args in the home of sessionHome and returns the
// reader's first screen.
func followRun(t *testing.T, cwd string, args ...string) (screen, stderr string, code int) {
	t.Helper()
	home, _ := sessionHome(t)
	f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": t.TempDir()}, true)
	f.env.clock = timing.NewAutoClock()
	f.env.home = func() (string, error) { return home, nil }
	f.env.getwd = func() (string, error) { return cwd, nil }
	var out, errb bytes.Buffer
	code = runWith(append([]string{"--follow"}, args...), &out, &errb, f.env)
	if f.started != nil {
		screen = viewOf(t, f.started)
	}
	return screen, errb.String(), code
}

func TestFollowReadsASessionByProfileName(t *testing.T) {
	tests := []struct {
		args []string
		file string // the session the reader is on, which is its title
	}{
		{[]string{"claude", "latest"}, "new-id.jsonl"},
		{[]string{"claude", "old-id"}, "old-id.jsonl"},
		{[]string{"claude"}, "new-id.jsonl"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			screen, stderr, code := followRun(t, "/work/app", tt.args...)
			// The words of the session play one at a time; what shows at first is
			// that it was read as a conversation, its first turn being the user's.
			if code != 0 || !strings.HasPrefix(screen, tt.file) || !strings.Contains(screen, "from:") || !strings.Contains(screen, "user") {
				t.Errorf("code %d, stderr %q, screen:\n%s", code, stderr, screen)
			}
		})
	}
}

func TestFollowAProfileNeedsASessionOfThisProject(t *testing.T) {
	tests := []struct {
		name string
		cwd  string
		args []string
		want string
	}{
		{"missing id", "/work/app", []string{"claude", "nope"}, "no session nope in"},
		{"another project's id", "/work/app", []string{"claude", "far-id"}, "another folder's project"},
		{"no session", "/work/empty", []string{"claude", "latest"}, "no session in"},
		{"two words and no profile", "/work/app", []string{"notes.md", "latest"}, "notes.md is not an agent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen, stderr, code := followRun(t, tt.cwd, tt.args...)
			if code == 0 || screen != "" || !strings.Contains(stderr, tt.want) {
				t.Errorf("code %d, stderr %q, want %q; screen %q", code, stderr, tt.want, screen)
			}
		})
	}
}

func TestFollowAnExistingPathBeatsAProfileName(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("claude", []byte(convoText), 0o644); err != nil {
		t.Fatal(err)
	}
	screen, stderr, code := followRun(t, "/work/app", "claude")
	if code != 0 || !strings.HasPrefix(screen, "claude\n") || stderr != "" {
		t.Errorf("code %d, stderr %q, screen:\n%s", code, stderr, screen)
	}
}

func TestTwoWordsAreOnlyForFollowingAProfile(t *testing.T) {
	f := newFakeEnv(nil, true)
	var out, errb bytes.Buffer
	if code := runWith([]string{"claude", "latest"}, &out, &errb, f.env); code != 2 || !strings.Contains(errb.String(), "too many arguments") || !strings.Contains(errb.String(), "--follow") {
		t.Errorf("code %d, stderr %q", code, errb.String())
	}
}
