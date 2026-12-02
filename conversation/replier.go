package conversation

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// maxHintCommands is how many slash commands the editor's header lists.
const maxHintCommands = 20

// replier gives the reply key's text to the adapter.
type replier struct {
	adapter converse.Adapter
	track   *converse.Tracker
	log     *slog.Logger
	clock   timing.Clock
}

func newReplier(a converse.Adapter, log *slog.Logger, clock timing.Clock) replier {
	t := &converse.Tracker{}
	if q, ok := a.(interface{ Queued() int }); ok {
		t.Queued = q.Queued
	}
	return replier{adapter: a, track: t, log: log, clock: clock}
}

func (r replier) Check() error { return r.adapter.Check() }

// Hint is added under the turn in the editor: what the person can type that the
// agent understands.
func (r replier) Hint() string {
	a, ok := r.adapter.(converse.Agent)
	if !ok {
		return ""
	}
	names := converse.Slash(a.Info(), "")
	if len(names) == 0 {
		return ""
	}
	more := ""
	if len(names) > maxHintCommands {
		more = fmt.Sprintf(" (and %d more)", len(names)-maxHintCommands)
		names = names[:maxHintCommands]
	}
	return "Commands: " + strings.Join(names, " ") + more + "\n@path mentions a file; osmo complete lists commands and files for your editor."
}

func (r replier) Tracker() *converse.Tracker { return r.track }

func (r replier) Append(text string) (string, error) {
	start := r.clock.Now()
	err := r.adapter.Send(text)
	r.log.Info("reply", "bytes", len(text), "failed", err != nil, "took", r.clock.Now().Sub(start))
	return "", err
}
