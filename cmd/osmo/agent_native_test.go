package main

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

var (
	keyEnterPress = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyTabPress   = tea.KeyPressMsg{Code: tea.KeyTab}
)

func timeoutAfter() <-chan time.Time { return time.After(5 * time.Second) }

func (d *driver) pressKey(k tea.KeyPressMsg) { d.update(k) }

func (d *driver) typed(text string) {
	for _, r := range text {
		d.press(string(r))
	}
}

// nextLine is the next line the child is sent, while the model goes on
// taking in what its commands answer.
func (d *driver) nextLine(agent *pipeAgent) string {
	d.t.Helper()
	deadline := timeoutAfter()
	for {
		select {
		case line := <-agent.got:
			return line
		case msg := <-d.msgs:
			d.update(msg)
		case <-deadline:
			d.t.Fatalf("the child was sent nothing; the screen is:\n%s", d.screen())
		}
	}
}

func TestAgentFeelsNative(t *testing.T) {
	r := &streamRun{t: t, sub: "agent", typed: "ok\n", cwd: t.TempDir(), home: t.TempDir()}
	stderr, code := r.run([]string{"claude"}, func(d *driver, agent *pipeAgent) {
		go agent.say(completeInit + agentSays)
		d.until("the mode and model", has("default · opus"))

		// Mode: the status row changes only when the child agrees.
		d.press("P")
		line := d.nextLine(agent)
		if !strings.Contains(line, `"subtype":"set_permission_mode"`) || !strings.Contains(line, `"mode":"acceptEdits"`) {
			t.Fatalf("the child was sent %s", line)
		}
		if strings.Contains(d.screen(), "acceptEdits") {
			t.Errorf("the mode changed before the child agreed:\n%s", d.screen())
		}
		id := strings.Split(strings.Split(line, `"request_id":"`)[1], `"`)[0]
		go agent.say(`{"type":"control_response","response":{"subtype":"success","request_id":"` + id + `","response":{}}}` + "\n")
		d.until("the new mode", has("acceptEdits · opus"))

		// Model by the prompt, refused by the child.
		d.press("O")
		d.typed("nope")
		d.pressKey(keyEnterPress)
		line = d.nextLine(agent)
		if !strings.Contains(line, `"subtype":"set_model"`) || !strings.Contains(line, `"model":"nope"`) {
			t.Fatalf("the child was sent %s", line)
		}
		id = strings.Split(strings.Split(line, `"request_id":"`)[1], `"`)[0]
		go agent.say(`{"type":"control_response","response":{"subtype":"error","request_id":"` + id + `","error":"unknown model"}}` + "\n")
		d.until("the refusal", has("unknown model"))
		if !strings.Contains(d.screen(), "acceptEdits · opus") {
			t.Errorf("a refused model changed the status row:\n%s", d.screen())
		}

		// The editor opens with a header that lists what can be typed. The
		// agent's result for this reply comes while the next one is typed, and
		// a reply that is early waits for it.
		d.press("a")
		d.until("the editor's reply", has("reply sent"))
		if line = d.nextLine(agent); !strings.Contains(line, `"content":"ok"`) {
			t.Errorf("the child was sent %s", line)
		}
		go agent.say(`{"type":"result","subtype":"success","is_error":false,"duration_ms":1,"total_cost_usd":0,"stop_reason":"end_turn","permission_denials":[]}` + "\n")

		// A command that only works in the terminal screen is not sent.
		d.press("I")
		d.typed("/doctor")
		d.pressKey(keyEnterPress)
		d.until("the refusal", has("/doctor only works in the interactive Claude Code"))

		// Tab completes a slash command; it is sent as typed.
		d.press("I")
		d.typed("/rev")
		d.pressKey(keyTabPress)
		d.until("the completed command", has("reply> /review _"))
		d.typed("the diff")
		d.pressKey(keyEnterPress)
		line = d.nextLine(agent)
		if !strings.Contains(line, `"content":"/review the diff"`) {
			t.Errorf("the child was sent %s", line)
		}
	})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"Commands: /compact /pdf /review", "osmo complete"} {
		if !strings.Contains(r.request.Context, want) {
			t.Errorf("the editor header lacks %q: %q", want, r.request.Context)
		}
	}
}
