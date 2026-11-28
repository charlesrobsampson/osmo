package main

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// fileReplier adds replies to the followed conversation file.
type fileReplier struct {
	path string
	read convo.Options // how the file is read, which says whether it is a tool's transcript
	role string
	log  *slog.Logger
}

func (r fileReplier) Check() error {
	// The status row is short, so it gets the reason without the path.
	err := convo.CanReply(r.path, r.read)
	if errors.Is(err, convo.ErrReadOnly) {
		return convo.ErrReadOnly
	}
	return err
}

func (r fileReplier) Append(text string) (string, error) {
	start := time.Now() // for the log only
	id, err := convo.AppendReply(r.path, r.read, convo.Reply{Role: r.role, Text: text})
	r.log.Info("reply", "bytes", len(text), "id", id, "failed", err != nil, "took", time.Since(start))
	return id, err
}

// replyOptions says what the reply key does for the conversation src names: a
// replier over the file, or the reason there is none.
func replyOptions(src source, cfg config.Config, env environment, read convo.Options) (tui.Replier, string) {
	switch src.kind {
	case followStdin:
		return nil, "a pipe has no file to add to"
	case followFolder:
		return nil, "a followed folder holds agent transcripts"
	}
	role := strings.TrimSpace(env.role)
	if role == "" {
		role = strings.TrimSpace(cfg.ReplyRole)
	}
	if role == "" {
		role = "user"
	}
	return fileReplier{path: src.path, read: read, role: role, log: env.followLog()}, ""
}
