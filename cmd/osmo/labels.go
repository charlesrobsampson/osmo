package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	labelrec "github.com/charlesrobsampson/osmo/internal/convo"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// labelsFile is where labels are kept, in the state directory.
const labelsFile = "labels.jsonl"

// loggedLabels is a Recorder whose labels leave a line in the log: what kind, how
// big and how long, never the text.
type loggedLabels struct {
	*labelrec.Recorder
	log *slog.Logger
}

func (l loggedLabels) Record(label labelrec.Label) error {
	start := time.Now() // for the log only
	err := l.Recorder.Record(label)
	l.log.Info("label", "verdict", label.Verdict, "source", label.Source, "turn", label.Turn,
		"bytes", len(label.Text), "failed", err != nil, "took", time.Since(start))
	return err
}

// labelOptions is the labeler of a followed conversation and what ends it: a
// recorder over labels.jsonl in the state directory, which exists only once a
// label is given. It is nil where there is no state directory.
func labelOptions(cfg config.Config, env environment) (labeler tui.Labeler, closeLabels func() error) {
	if env.store == nil || env.store.Dir == "" {
		return nil, func() error { return nil }
	}
	path := filepath.Join(env.store.Dir, labelsFile)
	open := func() (io.WriteCloser, error) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	}
	now := time.Now
	if env.clock != nil {
		now = env.clock.Now
	}
	rec := labelrec.NewRecorder(open, now, cfg.LabelsKeepText == "on")
	return loggedLabels{Recorder: rec, log: env.followLog()}, rec.Close
}
