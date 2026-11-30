package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// docsProfile is the config of the second profile as docs/agent.md shows it,
// so the docs cannot say something that does not run.
func docsProfile(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../docs/agent.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(b), "## A second profile: fakeagent")
	if !ok {
		t.Fatal("docs/agent.md has no section for the second profile")
	}
	_, block, ok := strings.Cut(after, "```json\n")
	if !ok {
		t.Fatal("the second profile has no config block")
	}
	config, _, _ := strings.Cut(block, "```")
	return config
}

func TestSecondProfileFromTheDocsRunsAndShowsOnlyWhatItHas(t *testing.T) {
	r := &streamRun{t: t, sub: "agent", cwd: t.TempDir(), home: t.TempDir(), config: docsProfile(t)}
	stderr, code := r.run([]string{"fakeagent"}, func(d *driver, agent *pipeAgent) {
		go agent.say("=== agent ===\nHello from fakeagent.\n")
		screen := d.until("the greeting", has("Hello from fakeagent."))
		if strings.Contains(screen, "default") || strings.Contains(screen, "opus") {
			t.Errorf("the status row shows a mode or model the agent never reported:\n%s", screen)
		}

		for _, key := range []string{"P", "O", "H"} {
			d.press(key)
			if screen := d.screen(); !strings.Contains(screen, "no agent here") {
				t.Errorf("%s: want a quiet note that there is no agent to steer, screen:\n%s", key, screen)
			}
		}

		// A slash command is sent as typed: the agent lists none, so Tab has
		// nothing to complete, neither it nor an @path, and says nothing.
		d.press("I")
		d.typed("/rev")
		d.pressKey(keyTabPress)
		d.typed("iew @ab")
		d.pressKey(keyTabPress)
		if screen := d.screen(); !strings.Contains(screen, "reply> /review @ab_") {
			t.Errorf("Tab changed the reply:\n%s", screen)
		}
		d.pressKey(keyEnterPress)
		if line := d.nextLine(agent); line != "/review @ab" {
			t.Errorf("the agent was sent %q, want the reply as typed", line)
		}
	})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if want := "'fakeagent' | fakeagent adapter"; r.command != want {
		t.Errorf("started %q, want %q", r.command, want)
	}
}

func TestSecondProfileMissingKeysAreSaidPlainly(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no resume words, so no session to continue", []string{"fakeagent", "s1"}, "no resume words"},
		{"no transcripts, so no latest", []string{"fakeagent", "latest"}, "no transcripts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &streamRun{t: t, sub: "agent", cwd: t.TempDir(), home: t.TempDir(), config: docsProfile(t)}
			stderr, code := r.run(tt.args, func(*driver, *pipeAgent) { t.Error("the reader started") })
			if code == 0 || !strings.Contains(stderr, tt.want) || strings.Contains(stderr, "panic") {
				t.Errorf("code %d, stderr %q, want it to say %q", code, stderr, tt.want)
			}
			if r.command != "" {
				t.Errorf("the agent was started: %s", r.command)
			}
		})
	}
}

func TestSecondProfileFromTheDocsPassesConfigCheck(t *testing.T) {
	home := t.TempDir()
	write2(t, filepath.Join(home, ".config", "osmo", "config.json"), docsProfile(t))
	if code, stdout, stderr := runIn(t, home, nil, "config", "check"); code != 0 {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
