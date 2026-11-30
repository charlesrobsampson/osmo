package converse

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

// maxEventLine is the longest line the agent may write: a tool result can be a
// whole file.
const maxEventLine = 64 << 20

var errEnded = errors.New("the agent has ended")

// StreamOptions are the choices of NewStreamJSON.
type StreamOptions struct {
	// Log gets counts and durations, never text. Nil logs nothing.
	Log *slog.Logger
	// Thinking shows the agent's thinking from the start.
	Thinking bool
	// OnInfo is called with the agent's info each time it says it, with the
	// conversation locked: it must be quick. Nil does nothing.
	OnInfo func(Info)
	// Preload is conversation text in the plain text form, shown before the
	// agent speaks.
	Preload string
}

// ThinkingToggle is implemented by adapters whose agent thinks out loud.
type ThinkingToggle interface {
	// ShowThinking turns the display of thinking on or off for what comes next.
	ShowThinking(on bool)
}

// ask is a permission or a question the agent is blocked on.
type ask struct {
	id        string
	toolUseID string
	input     json.RawMessage
	questions []question // set for the question tool
	suggested []json.RawMessage
}

type question struct {
	Question string `json:"question"`
	Options  []struct {
		Label       string `json:"label"`
		Description string `json:"description"`
	} `json:"options"`
}

type streamJSON struct {
	proc  Process
	out   *io.PipeWriter
	in    *io.PipeReader
	clock timing.Clock
	log   *slog.Logger
	done  chan struct{}
	close sync.Once
	wg    sync.WaitGroup // writes to the agent that nobody waits for

	wmu sync.Mutex // one write to the agent at a time

	queued    atomic.Int32 // len(queue), readable without the lock
	endedWith atomic.Value // string: how the agent ended, for the host to report after the screen is gone
	exited    atomic.Bool  // the agent closed its output; read without the lock so Check never waits for a write to the reader

	mu       sync.Mutex // guards what follows, and orders the turns written
	w        turnWriter
	preload  string
	onInfo   func(Info)
	thinking bool
	inflight int      // messages sent whose result is not in; an interrupt leaves the interrupted turn's result to come
	queue    []string // replies that wait for the agent to be done
	ask      *ask
	streamed bool // the text of the current message came as deltas
	refused  map[string]bool
	counts   map[string]int

	info        Info
	shown       atomic.Pointer[Info] // info as of the last change, for Info
	controls    map[string]pending   // control requests of ours the agent has not answered
	nextControl int
	updates     chan Update
	closed      bool // updates is closed
}

// NewStreamJSON talks to an agent in the stream-json form of Claude Code: one
// JSON event per line out, one per line in, in a single long-lived process.
// It is the only place that knows that form. What the agent says becomes the
// conversation in the plain text form, with turns of the roles user, agent,
// tool, thinking, permission, question, denied, footer and raw. A permission or
// question the agent asks is answered by the next reply, and the agent stays
// blocked until then; any other reply is queued while the agent answers. The
// goroutine that reads the agent ends when it closes its output or when Close
// stops it.
func NewStreamJSON(command string, start Start, clock timing.Clock, opts StreamOptions) (Adapter, error) {
	proc, err := start(command)
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", firstWord(command), err)
	}
	in, out := io.Pipe()
	l := &streamJSON{proc: proc, out: out, in: in, clock: clock, log: opts.Log, done: make(chan struct{}),
		thinking: opts.Thinking, preload: opts.Preload, onInfo: opts.OnInfo, refused: map[string]bool{}, counts: map[string]int{},
		controls: map[string]pending{}, updates: make(chan Update, 8)}
	if l.log == nil {
		l.log = slog.New(slog.DiscardHandler)
	}
	l.w.w = out
	go l.read()
	return l, nil
}

func (l *streamJSON) read() {
	l.mu.Lock()
	var err error
	if l.preload != "" {
		_, err = io.WriteString(l.out, l.preload)
	}
	l.mu.Unlock()
	if err != nil {
		return
	}
	sc := bufio.NewScanner(l.proc.Stdout())
	sc.Buffer(nil, maxEventLine)
	for sc.Scan() {
		l.mu.Lock()
		err := l.handle(sc.Bytes())
		l.mu.Unlock()
		if err != nil {
			return
		}
	}
	reason := ""
	if p, ok := l.proc.(interface{ Exit() string }); ok {
		reason = p.Exit()
	}
	if err := sc.Err(); err != nil {
		reason = strings.TrimPrefix(strings.Join([]string{reason, "reading its output: " + err.Error()}, "; "), "; ")
	}
	l.endedWith.Store(reason)
	l.mu.Lock()
	l.exited.Store(true)
	if l.inflight > 0 || l.ask != nil || len(l.queue) > 0 || reason != "" {
		for _, text := range l.queue {
			_ = l.w.begin("user")
			_ = l.w.add(text + "\n")
		}
		_ = l.w.begin("footer")
		end := "the agent ended"
		if reason != "" {
			end += ": " + reason
		}
		_ = l.w.add(end + "\n")
		switch n := len(l.queue); n {
		case 0:
		case 1:
			_ = l.w.add("1 reply was not sent\n")
		default:
			_ = l.w.add(strconv.Itoa(n) + " replies were not sent\n")
		}
		l.queue = nil
		l.queued.Store(0)
	}
	_ = l.w.endLine()
	l.mu.Unlock()
	l.out.CloseWithError(sc.Err()) // a nil error is a plain end
}

// handle writes what one line of the agent's output adds to the conversation.
// It is called with the lock held; an error means the reader is gone.
func (l *streamJSON) handle(line []byte) error {
	var e event
	if json.Unmarshal(line, &e) != nil || e.Type == "" {
		l.counts["raw"]++
		return l.raw(string(line))
	}
	l.counts[e.Type]++
	switch e.Type {
	case "stream_event":
		if e.ParentToolUseID != nil {
			return nil
		}
		switch d := e.Event.Delta; {
		case e.Event.Type == "message_stop":
			return l.w.endLine()
		case e.Event.Type == "message_start":
			l.streamed = true
			if l.w.open == "agent" {
				return l.w.add("\n")
			}
		case d.Type == "text_delta":
			return l.w.text("agent", d.Text)
		case d.Type == "thinking_delta" && l.thinking:
			return l.w.text("thinking", d.Thinking)
		}
	case "assistant":
		for _, b := range blocks(e.Message.Content) {
			var err error
			switch {
			case b.Type == "text" && !l.streamed:
				err = l.w.text("agent", b.Text+"\n")
			case b.Type == "thinking" && !l.streamed && l.thinking:
				err = l.w.text("thinking", b.Thinking+"\n")
			case b.Type == "tool_use":
				if err = l.w.begin("tool"); err == nil {
					if err = l.w.add(summary(b.Name, b.Input) + "\n\n"); err == nil {
						err = l.w.fenced("json", indent(b.Input))
					}
				}
			}
			if err != nil {
				return err
			}
		}
	case "user":
		for _, b := range blocks(e.Message.Content) {
			if b.Type != "tool_result" {
				continue
			}
			heading := "# result\n"
			if b.IsError {
				heading = "# result (error)\n"
			}
			if l.w.open != "tool" {
				if err := l.w.begin("tool"); err != nil {
					return err
				}
			}
			if err := l.w.add(heading); err != nil {
				return err
			}
			if err := l.w.fenced("", resultText(b.Content)); err != nil {
				return err
			}
		}
	case "control_request":
		return l.request(e, line)
	case "control_cancel_request":
		if l.ask != nil && l.ask.id == e.RequestID {
			l.ask = nil
		}
	case "result":
		return l.finished(e)
	case "system":
		if e.Subtype == "init" {
			l.initialized(e)
		}
	case "control_response":
		l.answered(e)
	case "rate_limit_event", "keep_alive":
	default:
		l.counts["raw"]++
		return l.raw(string(line))
	}
	return nil
}

func (l *streamJSON) raw(line string) error {
	if err := l.w.begin("raw"); err != nil {
		return err
	}
	return l.w.fenced("", line)
}

// request opens the permission or question the agent asks, or refuses a
// request of a kind that is not understood so that the agent does not wait.
func (l *streamJSON) request(e event, line []byte) error {
	if e.Request.Subtype != "can_use_tool" {
		l.counts["refused"]++
		l.write(controlResponse(e.RequestID, "error", map[string]any{"error": "not supported by this host"}), true)
		return l.raw(string(line))
	}
	a := &ask{id: e.RequestID, toolUseID: e.Request.ToolUseID, input: e.Request.Input, suggested: e.Request.Suggestions}
	l.ask = a
	if e.Request.ToolName == "AskUserQuestion" {
		var in struct {
			Questions []question `json:"questions"`
		}
		if json.Unmarshal(e.Request.Input, &in) == nil && len(in.Questions) > 0 {
			a.questions = in.Questions
			if err := l.w.begin("question"); err != nil {
				return err
			}
			for i, q := range in.Questions {
				if err := l.w.add(strconv.Itoa(i+1) + ". " + q.Question + "\n"); err != nil {
					return err
				}
				for j, o := range q.Options {
					opt := "   " + strconv.Itoa(j+1) + ") " + o.Label
					if o.Description != "" {
						opt += ": " + o.Description
					}
					if err := l.w.add(opt + "\n"); err != nil {
						return err
					}
				}
			}
			return l.w.add("\nReply with the number of an option or your own answer, one line per question.\n")
		}
	}
	if err := l.w.begin("permission"); err != nil {
		return err
	}
	if err := l.w.add(summary(e.Request.ToolName, e.Request.Input) + "\n\n"); err != nil {
		return err
	}
	if err := l.w.fenced("json", indent(e.Request.Input)); err != nil {
		return err
	}
	if len(a.suggested) == 0 {
		return l.w.add("\nAllow? Reply y or n.\n")
	}
	if err := l.w.add("\nAllow? Reply y or n, or a number:\n"); err != nil {
		return err
	}
	for i, raw := range a.suggested {
		if err := l.w.add(strconv.Itoa(i+1) + ": " + suggestionLabel(raw) + "\n"); err != nil {
			return err
		}
	}
	return nil
}

// finished writes the footer of a turn of the agent, shows the tools that were
// denied without the person being asked, and sends the next queued reply.
func (l *streamJSON) finished(e event) error {
	for _, d := range e.PermissionDenials {
		if l.refused[d.ToolUseID] {
			continue
		}
		if err := l.w.begin("denied"); err != nil {
			return err
		}
		if err := l.w.add(summary(d.ToolName, d.ToolInput) + "\n\n"); err != nil {
			return err
		}
		if err := l.w.fenced("json", indent(d.ToolInput)); err != nil {
			return err
		}
	}
	if err := l.w.begin("footer"); err != nil {
		return err
	}
	if err := l.w.add(footer(e) + "\n"); err != nil {
		return err
	}
	if l.inflight > 0 {
		l.inflight--
	}
	if l.inflight == 0 && len(l.queue) > 0 {
		next := l.queue[0]
		l.queue = l.queue[1:]
		l.queued.Store(int32(len(l.queue)))
		msg, err := l.sendUser(next)
		if err != nil {
			return err
		}
		l.write(msg, true)
	}
	return nil
}

// sendUser puts a reply in the conversation and returns the message that gives
// it to the agent. The lock is held.
func (l *streamJSON) sendUser(text string) (any, error) {
	l.inflight++
	if err := l.w.begin("user"); err != nil {
		return nil, err
	}
	if err := l.w.add(text + "\n"); err != nil {
		return nil, err
	}
	return map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}}, nil
}

func (l *streamJSON) Input() Input { return Input{Reader: l.in} }

// Ended says how the agent ended once it has, "" for a clean end or while it
// runs.
func (l *streamJSON) Ended() string {
	r, _ := l.endedWith.Load().(string)
	return r
}

func (l *streamJSON) Check() error {
	if l.exited.Load() {
		return errEnded
	}
	return nil
}

func (l *streamJSON) ShowThinking(on bool) {
	l.mu.Lock()
	l.thinking = on
	l.mu.Unlock()
}

func (l *streamJSON) Send(text string) error {
	text = strings.TrimSpace(text)
	interrupt := strings.HasPrefix(text, "!")
	if interrupt {
		text = strings.TrimSpace(text[1:])
	}
	if text == "" {
		return errors.New("send reply: write the reply after the !")
	}
	if l.exited.Load() {
		return fmt.Errorf("send reply: %w", errEnded)
	}
	l.mu.Lock()
	open := l.ask
	if name, _, _ := strings.Cut(strings.TrimPrefix(text, "/"), " "); strings.HasPrefix(text, "/") && (open == nil || interrupt) &&
		slices.Contains(l.info.TerminalCommands, name) {
		l.mu.Unlock()
		return fmt.Errorf("send reply: /%s only works in the interactive Claude Code, not sent", name)
	}
	var msgs []any
	refused := ""
	switch {
	case open != nil && !interrupt:
		msg, denied, err := l.answer(open, text)
		if err != nil {
			l.mu.Unlock()
			return fmt.Errorf("send reply: %w", err)
		}
		msgs, refused = append(msgs, msg), denied
	case l.inflight > 0 && !interrupt:
		l.queue = append(l.queue, text)
		l.queued.Store(int32(len(l.queue)))
		l.counts["queued"]++
		l.mu.Unlock()
		return nil
	}
	if interrupt {
		var more []any
		more, refused = l.interruptLocked(open)
		msgs = append(msgs, more...)
	}
	sentUser := false
	if open != nil && !interrupt {
		// Shown before the answer goes out: the agent may go on at once, and
		// what it says belongs after the answer.
		if err := l.w.begin("user"); err != nil {
			l.mu.Unlock()
			return err
		}
		if err := l.w.add(text + "\n"); err != nil {
			l.mu.Unlock()
			return err
		}
	}
	if open == nil || interrupt {
		msg, err := l.sendUser(text)
		if err != nil {
			l.mu.Unlock()
			return err
		}
		msgs, sentUser = append(msgs, msg), true
	}
	l.mu.Unlock()
	for _, m := range msgs {
		if err := l.write(m, false); err != nil {
			l.mu.Lock()
			if sentUser {
				l.inflight--
			}
			if sentUser || (open != nil && !interrupt) {
				_ = l.w.begin("footer")
				_ = l.w.add("the reply above was not delivered\n")
			}
			l.mu.Unlock()
			return fmt.Errorf("send reply: %w", err)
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
	if interrupt {
		l.queue = nil
		l.queued.Store(0)
	}
	return nil
}

// interruptLocked ends the turn in progress on the screen and returns the
// messages that stop the agent, and the tool use that was denied, if any. The
// lock is held.
func (l *streamJSON) interruptLocked(open *ask) (msgs []any, refused string) {
	if open != nil {
		msgs = append(msgs, controlResponse(open.id, "success", map[string]any{"behavior": "deny", "message": "interrupted by the user", "interrupt": true}))
		refused = open.toolUseID
	}
	if l.inflight > 0 {
		if l.w.open == "agent" || l.w.open == "thinking" {
			_ = l.w.endLine()
			_ = l.w.add("[interrupted]\n")
		}
		msgs = append(msgs, map[string]any{"type": "control_request", "request_id": "osmo-interrupt", "request": map[string]any{"subtype": "interrupt"}})
	}
	return msgs, refused
}

// Queued is how many replies wait for the agent to be done with the one it is
// answering.
func (l *streamJSON) Queued() int { return int(l.queued.Load()) }

// answer turns the person's reply into the response to the open request, and
// says which tool use the response denies, if it does. The lock is held.
func (l *streamJSON) answer(a *ask, text string) (msg any, denied string, err error) {
	if a.questions == nil {
		first, _, _ := strings.Cut(strings.ToLower(text), " ")
		switch strings.Trim(first, ".,!") {
		case "y", "yes", "allow", "ok":
			return controlResponse(a.id, "success", map[string]any{"behavior": "allow", "updatedInput": a.input}), "", nil
		case "n", "no", "deny":
			return controlResponse(a.id, "success", map[string]any{"behavior": "deny", "message": text}), a.toolUseID, nil
		}
		if n, err := strconv.Atoi(text); err == nil && n >= 1 && n <= len(a.suggested) {
			return controlResponse(a.id, "success", map[string]any{"behavior": "allow", "updatedInput": a.input,
				"updatedPermissions": []json.RawMessage{a.suggested[n-1]}}), "", nil
		}
		if len(a.suggested) > 0 {
			return nil, "", fmt.Errorf("answer the permission with y, n or a number from 1 to %d", len(a.suggested))
		}
		return nil, "", errors.New("answer the permission with y or n")
	}
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	if len(lines) != len(a.questions) {
		return nil, "", fmt.Errorf("answer each of the %d questions, one line each", len(a.questions))
	}
	answers := map[string]string{}
	for i, q := range a.questions {
		answers[q.Question] = lines[i]
		if n, err := strconv.Atoi(lines[i]); err == nil && n >= 1 && n <= len(q.Options) {
			answers[q.Question] = q.Options[n-1].Label
		}
	}
	var in map[string]json.RawMessage
	_ = json.Unmarshal(a.input, &in)
	updated := map[string]any{"answers": answers}
	for k, v := range in {
		updated[k] = v
	}
	return controlResponse(a.id, "success", map[string]any{"behavior": "allow", "updatedInput": updated}), "", nil
}

func controlResponse(id, subtype string, body map[string]any) map[string]any {
	resp := map[string]any{"subtype": subtype, "request_id": id}
	if subtype == "success" {
		resp["response"] = body
	} else {
		resp["error"] = body["error"]
	}
	return map[string]any{"type": "control_response", "response": resp}
}

// write gives one message to the agent. The lock is not held while waiting: an
// agent that does not read must not stop what it says from being shown. With
// background set it does not wait for the write at all; either way a write that
// is stuck ends when Close closes the agent's input.
func (l *streamJSON) write(msg any, background bool) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	wrote := make(chan error, 1)
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		l.wmu.Lock()
		defer l.wmu.Unlock()
		_, err := l.proc.Stdin().Write(append(data, '\n'))
		wrote <- err
	}()
	if background {
		return nil
	}
	timer := l.clock.NewTimer(SendTimeout)
	defer timer.Stop()
	select {
	case err := <-wrote:
		return err
	case <-timer.C():
		return errors.New("the agent is not reading its input")
	case <-l.done:
		return errors.New("the conversation is closed")
	}
}

func (l *streamJSON) Close() error {
	l.close.Do(func() { close(l.done) })
	l.in.Close()
	err := l.proc.Close()
	l.wg.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.closed = true
		close(l.updates)
	}
	for kind, n := range l.counts {
		l.log.Debug("stream events", "kind", kind, "count", n)
	}
	return err
}
