package tui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/keys"
)

const (
	followExt     = "follow"
	decisionMark  = '!' // the turn's author said it needs a decision
	guessMark     = '?' // a pattern in the config thinks it does
	followEndNote = "ended"
)

// Feed brings the changes of a followed conversation. Next waits until there is
// one. The host owns the feed and stops it; the model asks for the next change
// only after the last one was handled.
type Feed interface {
	Next() FollowMsg
}

// ShowSetter is a Feed that reads agent transcripts and can change how much of
// them it reads: text, tools or all. The next message it brings is Reshaped.
type ShowSetter interface {
	SetShow(show string)
}

// FollowMsg is the followed conversation after a change. Reset says the source
// was cut short or replaced, so the words are not an extension of the old ones.
// Reshaped says the same conversation was put together again, as when more or
// less of its parts are shown, so the reader keeps its turn. Switched is the
// name of the file that took the place of the one followed, in a folder. Ended
// says nothing more will come, and Err that following failed and stops.
type FollowMsg struct {
	Result   *convo.Result
	Reset    bool
	Reshaped bool
	Switched string
	Ended    bool
	Err      error
}

// followState is what follow mode keeps between messages.
type followState struct {
	turns   []convo.Turn
	times   []string // per turn, as shown; "" for a turn with no time
	flipped bool     // the key was pressed: Options.Timestamps is the other way round
	base    int      // turns the reader has caught up with: those after it are new
	ended   bool
	err     error

	file     string // the file followed in a folder, once it has switched
	skipped  int    // records of kinds the adapter does not read
	problems []convo.Problem
}

// timesShown is whether the tree and the label show when turns were said.
func (m Model) timesShown() bool {
	return m.opts.Timestamps != ext[followState](m, followExt).flipped
}

func zoneOf(zone *time.Location, now time.Time) *time.Location {
	if zone != nil {
		return zone
	}
	return now.Location()
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func (m Model) waitFeed() tea.Cmd {
	if m.opts.Feed == nil {
		return nil
	}
	feed := m.opts.Feed
	return func() tea.Msg { return feed.Next() }
}

// following puts res's turns on screen: the tree marks the ones that need a
// decision. base is how many of the turns the reader counts as already known.
func (m Model) following(res *convo.Result, base int) Model {
	m.doc = res.Doc()
	items := treeItems(res.Doc())
	for _, t := range res.Turns() {
		switch {
		case t.NeedsDecision:
			items[t.Heading].Mark = decisionMark
		case t.Guess:
			items[t.Heading].Mark = guessMark
		}
	}
	now := m.clock.Now()
	times := make([]string, len(res.Turns()))
	var prev time.Time
	for i, t := range res.Turns() {
		if t.Time.IsZero() {
			continue
		}
		at := t.Time.In(zoneOf(m.opts.Location, now))
		layout := "15:04"
		switch {
		case at.Year() != now.Year():
			layout = "2006-01-02 15:04"
		case !sameDay(at, now) || !prev.IsZero() && !sameDay(at, prev):
			layout = "Jan 2 15:04"
		}
		times[i], prev = at.Format(layout), at
		items[t.Heading].Time = times[i]
	}
	m.treeItems = items
	m.tree = m.tree.MarkColors(map[rune]int{decisionMark: m.opts.Theme.Decision, guessMark: m.opts.Theme.Guess})
	m.rebuildTree()
	st := ext[followState](m, followExt)
	st.turns, st.times, st.base = res.Turns(), times, min(base, res.TurnCount())
	st.skipped, st.problems = res.Skipped(), res.Problems()
	setExt(&m, followExt, st)
	return m
}

func (m Model) followed(msg FollowMsg) (Model, tea.Cmd) {
	st := ext[followState](m, followExt)
	st.ended, st.err = msg.Ended, msg.Err
	if msg.Switched != "" {
		st.file = msg.Switched
	}
	setExt(&m, followExt, st)
	if msg.Result != nil {
		if msg.Reset || msg.Reshaped {
			m.stop()
			m.treeCur = -2
		}
		base := st.base
		if msg.Reset {
			base = 0
		}
		at := -1 // where to go in the new document, when the old place means nothing
		switch {
		case msg.Switched != "":
			at = 0
		case msg.Reshaped:
			at = sameTurnStart(st.turns, msg.Result.Turns(), m.engine.Pos())
		}
		m.engine.Grow(msg.Result.Doc())
		if at >= 0 {
			m.engine.Seek(at)
		}
		m = m.following(msg.Result, base)
	}
	if msg.Ended || msg.Err != nil {
		return m, nil
	}
	return m, m.waitFeed()
}

// sameTurnStart is the first word of the turn in now that is the one pos is in
// in was: by its id, and by its place in the list when it has none or is no
// longer shown. It is -1 when there are no turns.
func sameTurnStart(was, now []convo.Turn, pos int) int {
	if len(now) == 0 {
		return -1
	}
	i := max(turnAt(was, pos), 0)
	if i < len(was) && was[i].ID != "" {
		if j := slices.IndexFunc(now, func(t convo.Turn) bool { return t.ID == was[i].ID }); j >= 0 {
			return now[j].Words.Start
		}
	}
	return now[min(i, len(now)-1)].Words.Start
}

// turnAt is the index of the turn the position is in, or -1 before the first.
func turnAt(turns []convo.Turn, pos int) int {
	return sort.Search(len(turns), func(i int) bool { return turns[i].Words.Start > pos }) - 1
}

// newTurns is how many turns came after the reader's and after the last time
// the reader had caught up.
func (m Model) newTurns() int {
	st := ext[followState](m, followExt)
	return max(len(st.turns)-max(st.base, turnAt(st.turns, m.engine.Pos())+1), 0)
}

// latestTurn is where G goes in follow mode: the first word of the last turn.
func (m Model) latestTurn() (int, bool) {
	st := ext[followState](m, followExt)
	if len(st.turns) == 0 {
		return 0, false
	}
	return st.turns[len(st.turns)-1].Words.Start, true
}

func followNote(m Model) string {
	st := ext[followState](m, followExt)
	var notes []string
	if n := agentStatus(m); n != "" {
		notes = append(notes, n)
	}
	if n := ext[agentState](m, agentExt).note; n != "" {
		notes = append(notes, n)
	}
	// The first message of any feature wins the row, and this one is nearly always
	// there in a conversation, so the answer to a reply key is said here too.
	if n := ext[replyState](m, replyExt).note; n != "" {
		notes = append(notes, n)
	}
	if t := replyTracker(m); t != nil {
		if s := t.State(turnRoles(st.turns), st.ended); s != converse.Idle {
			notes = append(notes, "reply "+string(s))
		}
	}
	if n := ext[labelState](m, labelsExt).note; n != "" {
		notes = append(notes, sectionRow(n, m.width))
	}
	if st.file != "" {
		notes = append(notes, "following "+st.file)
	}
	switch n := m.newTurns(); n {
	case 0:
	case 1:
		notes = append(notes, "1 new turn")
	default:
		notes = append(notes, strconv.Itoa(n)+" new turns")
	}
	if n := len(st.problems); n > 0 {
		notes = append(notes, fmt.Sprintf("%d unreadable %s, the first is line %d", n, map[bool]string{true: "line", false: "lines"}[n == 1], st.problems[0].Line))
	}
	if st.skipped > 0 {
		notes = append(notes, fmt.Sprintf("%d skipped", st.skipped))
	}
	if st.err != nil {
		notes = append(notes, "follow stopped: "+st.err.Error())
	} else if st.ended {
		notes = append(notes, followEndNote)
	}
	return strings.Join(notes, sep)
}

// jumpDecision goes to the next marked turn after the reader, or with back the
// last one before it, wrapping round at the ends.
func (m *Model) jumpDecision(back bool) {
	turns := ext[followState](*m, followExt).turns
	marked := slices.DeleteFunc(slices.Clone(turns), func(t convo.Turn) bool { return !t.NeedsDecision && !t.Guess })
	if len(marked) == 0 {
		return
	}
	pos := m.engine.Pos()
	if back {
		i := sort.Search(len(marked), func(i int) bool { return marked[i].Words.Start >= pos }) - 1
		m.jump(marked[(i+len(marked))%len(marked)].Words.Start)
		return
	}
	i := sort.Search(len(marked), func(i int) bool { return marked[i].Words.Start > pos })
	m.jump(marked[i%len(marked)].Words.Start)
}

func init() {
	register(feature{name: "follow",
		status: func(m Model) (string, string) { return "", followNote(m) },
		sync: func(m Model) Model {
			st := ext[followState](m, followExt)
			if len(st.turns) > 0 && turnAt(st.turns, m.engine.Pos()) == len(st.turns)-1 && st.base != len(st.turns) {
				st.base = len(st.turns)
				setExt(&m, followExt, st)
			}
			return m
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.DecisionNext: func(m *Model) tea.Cmd {
				m.jumpDecision(false)
				return nil
			},
			keys.DecisionPrev: func(m *Model) tea.Cmd {
				m.jumpDecision(true)
				return nil
			},
		}})
}

func init() {
	register(feature{name: "timestamps",
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.TimestampsToggle: func(m *Model) tea.Cmd {
				st := ext[followState](*m, followExt)
				st.flipped = !st.flipped
				setExt(m, followExt, st)
				m.rebuildTree()
				return nil
			},
		}})
}
