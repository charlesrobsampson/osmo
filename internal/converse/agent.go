package converse

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// PermissionModes are the modes the person can switch between.
var PermissionModes = []string{"default", "acceptEdits", "plan"}

// Info is what the agent says about itself in its init event, which comes
// with every turn.
type Info struct {
	SessionID        string   `json:"session_id"`
	Model            string   `json:"model"`
	PermissionMode   string   `json:"permission_mode"`
	SlashCommands    []string `json:"slash_commands"`
	Skills           []string `json:"skills"`
	Tools            []string `json:"tools"`
	TerminalCommands []string `json:"terminal_slash_commands"` // only work in the agent's own terminal screen
}

// Update says that Info changed, or that a request the person made failed.
type Update struct{ Err error }

// Agent is implemented by adapters that talk to an agent that can be steered
// while it works.
type Agent interface {
	Info() Info
	// SetMode and SetModel ask the agent to change; Info shows the change once
	// the agent has agreed, and Updates carries its refusal.
	SetMode(mode string) error
	SetModel(name string) error
	// Interrupt stops the turn in progress and denies an open request.
	Interrupt() error
	// Updates fires after every change of Info and every refused request. It
	// is closed when the adapter is closed.
	Updates() <-chan Update
}

// pending is a control request the agent has not answered yet.
type pending struct{ mode, model string }

// Info does not take the lock: the screen asks for it on every draw, and the
// reader holds the lock while it waits for the screen to take what it wrote.
func (l *streamJSON) Info() Info {
	if p := l.shown.Load(); p != nil {
		return *p
	}
	return Info{}
}

// publish makes l.info what Info returns. The lock is held.
func (l *streamJSON) publish() {
	info := l.info
	l.shown.Store(&info)
}

func (l *streamJSON) Updates() <-chan Update { return l.updates }

// notify tells the host that something changed. The lock is held. A slow host
// loses nothing: it reads Info, which is always current.
func (l *streamJSON) notify(err error) {
	if l.closed {
		return
	}
	select {
	case l.updates <- Update{Err: err}:
	default:
	}
}

func (l *streamJSON) SetMode(mode string) error {
	if !slices.Contains(PermissionModes, mode) {
		return fmt.Errorf("mode %q: want one of %s", mode, strings.Join(PermissionModes, ", "))
	}
	return l.control("set_permission_mode", map[string]any{"mode": mode}, pending{mode: mode})
}

func (l *streamJSON) SetModel(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("model: give the name of a model")
	}
	return l.control("set_model", map[string]any{"model": name}, pending{model: name})
}

// control sends a request that the agent answers with a control_response.
func (l *streamJSON) control(subtype string, fields map[string]any, p pending) error {
	if l.exited.Load() {
		return fmt.Errorf("%s: %w", subtype, errEnded)
	}
	l.mu.Lock()
	l.nextControl++
	id := "osmo-" + strconv.Itoa(l.nextControl)
	l.controls[id] = p
	l.counts["sent "+subtype]++
	l.mu.Unlock()
	req := map[string]any{"subtype": subtype}
	for k, v := range fields {
		req[k] = v
	}
	if err := l.write(map[string]any{"type": "control_request", "request_id": id, "request": req}, false); err != nil {
		l.mu.Lock()
		delete(l.controls, id)
		l.mu.Unlock()
		return fmt.Errorf("%s: %w", subtype, err)
	}
	return nil
}

func (l *streamJSON) Interrupt() error {
	if l.exited.Load() {
		return fmt.Errorf("interrupt: %w", errEnded)
	}
	l.mu.Lock()
	open := l.ask
	if open == nil && l.inflight == 0 {
		l.mu.Unlock()
		return errors.New("nothing to interrupt")
	}
	msgs, refused := l.interruptLocked(open)
	l.mu.Unlock()
	for _, m := range msgs {
		if err := l.write(m, false); err != nil {
			return fmt.Errorf("interrupt: %w", err)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if open != nil && l.ask == open {
		l.ask = nil
	}
	if refused != "" {
		l.refused[refused] = true
	}
	l.queue = nil
	l.queued.Store(0)
	return nil
}

// initialized keeps what an init event says. The lock is held.
func (l *streamJSON) initialized(e event) {
	was := l.info
	l.info = Info{SessionID: e.SessionID, Model: e.Model, PermissionMode: e.PermissionMode,
		SlashCommands: e.SlashCommands, Skills: e.Skills, Tools: e.Tools, TerminalCommands: e.TerminalSlashCommands}
	l.publish()
	// Only when what the agent can do changed: the host may write a file, and
	// init comes with every turn.
	if l.onInfo != nil && !(slices.Equal(was.SlashCommands, l.info.SlashCommands) && slices.Equal(was.Skills, l.info.Skills) &&
		slices.Equal(was.TerminalCommands, l.info.TerminalCommands)) {
		l.onInfo(l.info)
	}
	l.notify(nil)
}

// answered applies the agent's answer to a control request of ours. The lock
// is held.
func (l *streamJSON) answered(e event) {
	p, ok := l.controls[e.Response.RequestID]
	if !ok {
		return
	}
	delete(l.controls, e.Response.RequestID)
	if e.Response.Subtype == "error" {
		l.counts["control refused"]++
		l.notify(fmt.Errorf("the agent refused: %s", e.Response.Error))
		return
	}
	// The agent's own words win: it answers a model alias with the full name.
	if p.mode != "" {
		l.info.PermissionMode = cmp.Or(e.Response.Body.Mode, p.mode)
	}
	if p.model != "" {
		l.info.Model = cmp.Or(e.Response.Body.Model, p.model)
	}
	l.publish()
	l.notify(nil)
}

var suggestionWhere = map[string]string{
	"session":         " for the session",
	"projectSettings": " in this project",
	"localSettings":   " in this folder only",
	"userSettings":    " for every project",
}

// suggestionLabel says what accepting a permission suggestion does. A shape
// that is not known is still offered, by its type.
func suggestionLabel(raw json.RawMessage) string {
	var s struct {
		Type        string `json:"type"`
		Mode        string `json:"mode"`
		Destination string `json:"destination"`
		Rules       []struct {
			ToolName    string `json:"toolName"`
			RuleContent string `json:"ruleContent"`
		} `json:"rules"`
	}
	_ = json.Unmarshal(raw, &s)
	switch s.Type {
	case "setMode":
		if s.Mode == "acceptEdits" {
			return "accept edits" + suggestionWhere[s.Destination]
		}
		return "switch to " + s.Mode + " mode" + suggestionWhere[s.Destination]
	case "addRules":
		rules := make([]string, len(s.Rules))
		for i, r := range s.Rules {
			rules[i] = r.ToolName
			if r.RuleContent != "" {
				rules[i] += "(" + r.RuleContent + ")"
			}
		}
		return "always allow " + strings.Join(rules, ", ") + suggestionWhere[s.Destination]
	}
	return "apply suggestion (" + s.Type + ")"
}
