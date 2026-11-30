package converse

import (
	"encoding/json"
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
		{"terminal only", "/doctor", "", "/doctor only works in the interactive Claude Code"},
		{"newline after it", "/doctor\nplease", "", "/doctor only works in the interactive Claude Code"},
		{"tab after it", "/doctor\targs", "", "/doctor only works in the interactive Claude Code"},
		{"with words after it", "/color red now", "", "/color only works in the interactive Claude Code"},
		{"interrupt then terminal only", "!/doctor", "", "/doctor only works in the interactive Claude Code"},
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

func canUseSuggesting(id, tool, input, suggestions string) string {
	return strings.Replace(canUse(id, tool, input), `"tool_use_id"`, `"permission_suggestions":`+suggestions+`,"tool_use_id"`, 1)
}

const (
	setModeSuggestion = `{"type":"setMode","mode":"acceptEdits","destination":"session"}`
	addRuleSuggestion = `{"type":"addRules","rules":[{"toolName":"Bash","ruleContent":"ls:*"}],"behavior":"allow","destination":"projectSettings"}`
)

func TestPermissionSuggestionsAreOfferedAsNumberedAnswers(t *testing.T) {
	sugg := `[` + setModeSuggestion + `,` + addRuleSuggestion + `,{"type":"future","x":1}]`
	t.Run("turn", func(t *testing.T) {
		c := newClaude(t, StreamOptions{})
		c.emit(canUseSuggesting("r1", "Edit", `{"file_path":"a.go"}`, sugg))
		got := c.seen.waitFor(t, "3: apply suggestion (future)\n")
		want := "\nAllow? Reply y or n, or a number:\n" +
			"1: accept edits for the session\n" +
			"2: always allow Bash(ls:*) in this project\n" +
			"3: apply suggestion (future)\n"
		if !strings.HasSuffix(got, want) {
			t.Errorf("permission turn ends:\n%s\nwant\n%s", got, want)
		}
	})
	for _, tt := range []struct {
		name, reply, wantBehavior, wantSuggestion string
		refused                                   bool
	}{
		{"the first", "1", "allow", setModeSuggestion, false},
		{"the second", "2", "allow", addRuleSuggestion, false},
		{"plain yes", "y", "allow", "", false},
		{"no", "no, not that", "deny", "", false},
		{"past the last", "4", "", "", true},
		{"zero", "0", "", "", true},
		{"junk", "maybe", "", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := newClaude(t, StreamOptions{})
			c.emit(canUseSuggesting("r1", "Edit", `{"file_path":"a.go"}`, sugg))
			c.seen.waitFor(t, "Allow?")
			err := c.adapter.Send(tt.reply)
			if tt.refused {
				if err == nil {
					t.Errorf("Send(%q) = nil, want a refusal", tt.reply)
				}
				c.nothingSent()
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			_, body := response(t, c.received())
			if body["behavior"] != tt.wantBehavior {
				t.Errorf("behavior = %v, want %s", body["behavior"], tt.wantBehavior)
			}
			perms, _ := body["updatedPermissions"].([]any)
			switch {
			case tt.wantSuggestion == "" && perms != nil:
				t.Errorf("updatedPermissions = %v, want none", perms)
			case tt.wantSuggestion != "":
				got, _ := json.Marshal(perms)
				var want any
				json.Unmarshal([]byte(tt.wantSuggestion), &want)
				wantJSON, _ := json.Marshal([]any{want})
				if string(got) != string(wantJSON) {
					t.Errorf("updatedPermissions = %s, want %s", got, wantJSON)
				}
				if _, ok := body["updatedInput"]; !ok {
					t.Error("updatedInput missing")
				}
			}
		})
	}
}

func TestAPermissionWithoutSuggestionsStaysAsItWas(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	c.emit(canUse("r1", "Bash", `{"command":"ls"}`))
	got := c.seen.waitFor(t, "Allow?")
	if !strings.HasSuffix(got, "\nAllow? Reply y or n.\n") {
		t.Errorf("permission turn ends:\n%s", got)
	}
	if err := c.adapter.Send("1"); err == nil {
		t.Error("a number with nothing to pick = nil, want a refusal")
	}
}

func TestOnInfoIsCalledOnlyWhenWhatTheAgentCanDoChanges(t *testing.T) {
	var calls []Info
	c := newClaude(t, StreamOptions{OnInfo: func(i Info) { calls = append(calls, i) }})
	a := agentOf(t, c)
	other := strings.Replace(initEvent, `"slash_commands":["compact","review"]`, `"slash_commands":["compact"]`, 1)
	for _, line := range []string{initEvent, initEvent, strings.Replace(initEvent, `"model":"opus"`, `"model":"haiku"`, 1), other} {
		c.emit(line)
		waitUpdate(t, a)
	}
	if len(calls) != 2 {
		t.Errorf("OnInfo called %d times, want 2 (the first init and the change of commands)", len(calls))
	}
}

func TestAgentShowsTheNameTheAgentAnswersWith(t *testing.T) {
	c := newClaude(t, StreamOptions{})
	a := agentOf(t, c)
	c.emit(initEvent)
	waitUpdate(t, a)
	a.SetModel("haiku")
	id, _, _ := controlOut(t, c.received())
	c.emit(controlAnswer(id, "success", `,"response":{"model":"claude-haiku-5-5"}`))
	waitUpdate(t, a)
	if got := a.Info().Model; got != "claude-haiku-5-5" {
		t.Errorf("model = %q, want the full name the agent answered with", got)
	}
}
