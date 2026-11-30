package converse

import (
	"strings"
	"testing"
	"time"
)

const initEvent = `{"type":"system","subtype":"init","session_id":"s1","model":"opus","permissionMode":"default",` +
	`"slash_commands":["compact","review"],"skills":["pdf"],"tools":["Bash","Read"],` +
	`"capabilities":{"x":1},"terminal_slash_commands":["doctor","color"]}`

func agentOf(t *testing.T, c *claude) Agent {
	t.Helper()
	a, ok := c.adapter.(Agent)
	if !ok {
		t.Fatal("the stream adapter is not an Agent")
	}
	return a
}

func waitUpdate(t *testing.T, a Agent) Update {
	t.Helper()
	select {
	case u := <-a.Updates():
		return u
	case <-time.After(5 * time.Second):
		t.Fatal("no update")
	}
	return Update{}
}

func TestAgentInfoComesFromEveryInit(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  Info
	}{
		{"everything", []string{initEvent}, Info{SessionID: "s1", Model: "opus", PermissionMode: "default",
			SlashCommands: []string{"compact", "review"}, Skills: []string{"pdf"}, Tools: []string{"Bash", "Read"},
			TerminalCommands: []string{"doctor", "color"}}},
		{"missing fields are empty", []string{`{"type":"system","subtype":"init","session_id":"s2"}`}, Info{SessionID: "s2"}},
		{"the next init replaces the last", []string{initEvent, `{"type":"system","subtype":"init","session_id":"s1","model":"haiku","permissionMode":"plan"}`},
			Info{SessionID: "s1", Model: "haiku", PermissionMode: "plan"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newClaude(t, StreamOptions{})
			a := agentOf(t, c)
			c.emit(tt.lines...)
			for range tt.lines {
				waitUpdate(t, a)
			}
			got := a.Info()
			if strings.Join(got.SlashCommands, ",") != strings.Join(tt.want.SlashCommands, ",") ||
				strings.Join(got.Skills, ",") != strings.Join(tt.want.Skills, ",") ||
				strings.Join(got.Tools, ",") != strings.Join(tt.want.Tools, ",") ||
				strings.Join(got.TerminalCommands, ",") != strings.Join(tt.want.TerminalCommands, ",") ||
				got.SessionID != tt.want.SessionID || got.Model != tt.want.Model || got.PermissionMode != tt.want.PermissionMode {
				t.Errorf("Info() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func controlOut(t *testing.T, m map[string]any) (id, subtype string, body map[string]any) {
	t.Helper()
	if m["type"] != "control_request" {
		t.Fatalf("sent %v, want a control_request", m)
	}
	req := m["request"].(map[string]any)
	return m["request_id"].(string), req["subtype"].(string), req
}

func controlAnswer(id, subtype, extra string) string {
	return `{"type":"control_response","response":{"subtype":"` + subtype + `","request_id":"` + id + `"` + extra + `}}`
}

func TestAgentModeAndModelChangeOnlyAfterTheChildSaysSuccess(t *testing.T) {
	tests := []struct {
		name, subtype, field string
		change               func(Agent) error
		value                func(Info) string
		answer, extra        string
		wantErr, wantValue   string
	}{
		{"mode accepted", "set_permission_mode", "mode", func(a Agent) error { return a.SetMode("plan") },
			func(i Info) string { return i.PermissionMode }, "success", `,"response":{}`, "", "plan"},
		{"mode refused", "set_permission_mode", "mode", func(a Agent) error { return a.SetMode("plan") },
			func(i Info) string { return i.PermissionMode }, "error", `,"error":"not allowed"`, "not allowed", "default"},
		{"model accepted", "set_model", "model", func(a Agent) error { return a.SetModel("haiku") },
			func(i Info) string { return i.Model }, "success", `,"response":{}`, "", "haiku"},
		{"model refused", "set_model", "model", func(a Agent) error { return a.SetModel("haiku") },
			func(i Info) string { return i.Model }, "error", `,"error":"unknown model"`, "unknown model", "opus"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newClaude(t, StreamOptions{})
			a := agentOf(t, c)
			c.emit(initEvent)
			waitUpdate(t, a)
			if err := tt.change(a); err != nil {
				t.Fatal(err)
			}
			id, subtype, req := controlOut(t, c.received())
			if subtype != tt.subtype || req[tt.field] != tt.wantValue && tt.wantErr == "" {
				t.Errorf("sent %s %v", subtype, req)
			}
			if got := tt.value(a.Info()); got == tt.wantValue && tt.wantErr == "" {
				t.Errorf("changed to %q before the child answered", got)
			}
			c.emit(controlAnswer(id, tt.answer, tt.extra))
			u := waitUpdate(t, a)
			if tt.wantErr == "" && u.Err != nil || tt.wantErr != "" && (u.Err == nil || !strings.Contains(u.Err.Error(), tt.wantErr)) {
				t.Errorf("update error = %v, want %q", u.Err, tt.wantErr)
			}
			if got := tt.value(a.Info()); got != tt.wantValue {
				t.Errorf("value = %q, want %q", got, tt.wantValue)
			}
		})
	}
}

func TestAgentAnswersMatchTheirOwnRequests(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	a := agentOf(t, c)
	c.emit(initEvent)
	waitUpdate(t, a)
	a.SetMode("acceptEdits")
	a.SetModel("haiku")
	modeID, _, _ := controlOut(t, c.received())
	modelID, _, _ := controlOut(t, c.received())
	c.emit(controlAnswer(modelID, "success", `,"response":{}`), controlAnswer("nobody", "success", ``))
	waitUpdate(t, a)
	if i := a.Info(); i.Model != "haiku" || i.PermissionMode != "default" {
		t.Errorf("Info() = %+v, want the model changed and the mode not yet", i)
	}
	c.emit(controlAnswer(modeID, "success", `,"response":{}`))
	waitUpdate(t, a)
	if i := a.Info(); i.PermissionMode != "acceptEdits" {
		t.Errorf("mode = %q, want acceptEdits", i.PermissionMode)
	}
}

func TestAgentRefusesWhatItCannotSend(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	a := agentOf(t, c)
	for _, mode := range []string{"", "yolo"} {
		if err := a.SetMode(mode); err == nil {
			t.Errorf("SetMode(%q) = nil, want a refusal", mode)
		}
	}
	if err := a.SetModel(" "); err == nil {
		t.Error("SetModel of nothing = nil, want a refusal")
	}
	if err := a.Interrupt(); err == nil {
		t.Error("Interrupt with nothing running = nil, want a refusal")
	}
	c.nothingSent()
}

func TestAgentInterruptByKeyDoesWhatTheBangDoes(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	a := agentOf(t, c)
	c.adapter.Send("start")
	c.received()
	c.emit(canUse("r1", "Bash", `{"command":"ls"}`), delta("first\nmore"))
	c.seen.waitFor(t, "first")
	if err := a.Interrupt(); err != nil {
		t.Fatal(err)
	}
	id, body := response(t, c.received())
	if id != "r1" || body["behavior"] != "deny" || body["interrupt"] != true {
		t.Errorf("answer to the open request = %v", body)
	}
	if _, subtype, _ := controlOut(t, c.received()); subtype != "interrupt" {
		t.Errorf("subtype = %q, want interrupt", subtype)
	}
	if got := c.seen.waitFor(t, "[interrupted]"); !strings.Contains(got, "more\n[interrupted]\n") {
		t.Errorf("conversation:\n%s", got)
	}
}

func TestAgentUpdatesEndWhenTheAdapterCloses(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	a := agentOf(t, c)
	c.adapter.Close()
	select {
	case _, ok := <-a.Updates():
		if ok {
			t.Error("an update after Close")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Updates stays open after Close")
	}
}

func TestSendRefusesCommandsThatOnlyWorkInTheTerminalScreen(t *testing.T) {
	tests := []struct {
		name, reply string
		sent        string // what the child is sent; "" for nothing
		refusal     string
	}{
		{"terminal only", "/doctor", "", "/doctor only works in the interactive Claude Code, not sent"},
		{"with words after it", "/color red now", "", "/color only works in the interactive Claude Code, not sent"},
		{"interrupt then terminal only", "!/doctor", "", "/doctor only works in the interactive Claude Code, not sent"},
		{"other slash command as typed", "/compact keep the plan", "/compact keep the plan", ""},
		{"file mention as typed", "read @src/main.go please", "read @src/main.go please", ""},
		{"a path is not a command", "/tmp/notes is a folder", "/tmp/notes is a folder", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newClaude(t, StreamOptions{})
			a := agentOf(t, c)
			c.emit(initEvent)
			waitUpdate(t, a)
			err := c.adapter.Send(tt.reply)
			if tt.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tt.refusal) {
					t.Errorf("Send(%q) = %v, want %q", tt.reply, err, tt.refusal)
				}
				c.nothingSent()
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := userContent(c.received()); got != tt.sent {
				t.Errorf("the child was sent %q, want %q", got, tt.sent)
			}
		})
	}
}
