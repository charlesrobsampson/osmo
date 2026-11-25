package tui

import (
	"sort"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/keys/hold"
)

// wpmStep is how much s and f change the speed.
const wpmStep = 25

// pollEvery bounds how long a hold tick sleeps when the terminal reports no
// key release: the detector has to notice the silence that ends a hold.
const pollEvery = 20 * time.Millisecond

// holdTickMsg wakes the hold loop. gen says which hold it belongs to.
type holdTickMsg struct{ gen int }

// WithKeymap returns the model using km. The hold keys follow it.
func (m Model) WithKeymap(km keys.Keymap) Model {
	m.keymap = km
	m.matcher = keys.NewMatcher(km)
	m.newHold()
	return m
}

// newHold makes the hold detector for the keymap's hold keys and the current
// mode (native key release, or only key presses).
func (m *Model) newHold() {
	fwd, ok := m.keymap.KeyFor(keys.HoldForward)
	if !ok {
		fwd = -1 // unbound: the detector must not fall back to its default
	}
	back, ok := m.keymap.KeyFor(keys.HoldBack)
	if !ok {
		back = -1
	}
	m.hold = hold.New(hold.Config{Forward: fwd, Back: back, Protocol: m.protocol}, m.clock)
	m.holdGen++
}

// holdMods converts Bubble Tea modifiers to the detector's.
func holdMods(k tea.KeyMod) hold.Mods {
	var out hold.Mods
	if k.Contains(tea.ModShift) {
		out |= hold.Shift
	}
	if k.Contains(tea.ModAlt) {
		out |= hold.Alt
	}
	if k.Contains(tea.ModCtrl) {
		out |= hold.Ctrl
	}
	if k.Contains(tea.ModSuper) {
		out |= hold.Super
	}
	return out
}

// isHoldKey reports whether the unmodified key k is a hold key.
func (m Model) isHoldKey(k tea.Key) bool {
	if holdMods(k.Mod) != 0 {
		return false
	}
	_, ok := m.holdDir(k.Code)
	return ok
}

func (m Model) holdDir(r rune) (hold.Dir, bool) {
	if f, ok := m.keymap.KeyFor(keys.HoldForward); ok && f == r {
		return hold.Forward, true
	}
	if b, ok := m.keymap.KeyFor(keys.HoldBack); ok && b == r {
		return hold.Back, true
	}
	return 0, false
}

// keyName is the name the keymap knows a key press by.
func keyName(msg tea.KeyPressMsg) string {
	if msg.Text == " " {
		return "space"
	}
	if msg.Text != "" {
		return msg.Text
	}
	return msg.String()
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.Key()
	if m.search.prompting {
		return m.searchKey(msg)
	}
	if m.peek.open {
		if next, ok := m.peekKey(keyName(msg)); ok {
			next.matcher.Reset()
			return next, nil
		}
	}
	if m.search.query != "" {
		if next, ok := m.resultsKey(keyName(msg)); ok {
			next.matcher.Reset()
			return next, nil
		}
	}
	if m.treeShown() {
		if next, ok := m.treeKey(keyName(msg)); ok {
			next.matcher.Reset()
			return next, nil
		}
	}
	if m.isHoldKey(k) {
		m.matcher.Reset()
		kind := hold.Press
		if k.IsRepeat {
			kind = hold.Repeat
		}
		return m.holdEvent(hold.Event{Key: k.Code, Kind: kind, Mods: holdMods(k.Mod)})
	}
	res, act := m.matcher.Feed(keyName(msg))
	if res != keys.Match {
		return m, nil
	}
	return m.act(act)
}

func (m Model) keyRelease(msg tea.KeyReleaseMsg) (tea.Model, tea.Cmd) {
	k := tea.Key(msg)
	if !m.protocol || m.treeShown() || m.peek.open || m.search.prompting || !m.isHoldKey(k) {
		return m, nil
	}
	return m.holdEvent(hold.Event{Key: k.Code, Kind: hold.Release})
}

// act does what a matched key says.
func (m Model) act(a keys.Action) (tea.Model, tea.Cmd) {
	n := m.doc.WordCount()
	switch a {
	case keys.Quit:
		m.endHold()
		m.stop()
		m.save()
		return m, tea.Quit
	case keys.PlayPause:
		m.endHold()
		return m.togglePlay()
	case keys.Slower:
		m.engine.SetWPM(m.engine.Config().WPM - wpmStep)
	case keys.Faster:
		m.engine.SetWPM(m.engine.Config().WPM + wpmStep)
	case keys.Tree:
		m.toggleTree()
	case keys.Peek:
		m.openPeek()
	case keys.Search:
		m.openSearch()
	case keys.SearchNext:
		m.stepMatch(true)
	case keys.SearchPrev:
		m.stepMatch(false)
	case keys.Top:
		m.jump(0)
	case keys.Bottom:
		m.jump(max(n-1, 0))
	case keys.HeadingPrev:
		h := m.doc.Headings
		if i := sort.Search(len(h), func(i int) bool { return h[i].Pos >= m.engine.Pos() }); i > 0 {
			m.jump(h[i-1].Pos)
		}
	case keys.HeadingNext:
		h := m.doc.Headings
		if i := sort.Search(len(h), func(i int) bool { return h[i].Pos > m.engine.Pos() }); i < len(h) {
			m.jump(h[i].Pos)
		}
	case keys.Percent:
		if count := m.matcher.Count(); count > 0 {
			m.jump(min(min(count, 100)*n/100, max(n-1, 0)))
		}
	case keys.SentencePrev:
		m.engine.Seek(m.prevSentence())
	case keys.SentenceNext:
		m.engine.Seek(m.nextSentence())
	}
	return m, nil
}

// jump moves to pos as a large jump, which Options.Jump hears about.
func (m Model) jump(pos int) {
	from := m.engine.Pos()
	m.engine.Seek(pos)
	if m.opts.Jump != nil && m.engine.Pos() != from {
		m.opts.Jump(from, m.engine.Pos())
	}
}

func (m Model) togglePlay() (tea.Model, tea.Cmd) {
	if m.playing {
		m.stop()
		return m, nil
	}
	if m.engine.Pos() >= m.doc.WordCount() {
		return m, nil // at the end: nothing to play
	}
	m.playing = true
	return m, m.wait()
}

// sentenceAt is the sentence the reader is in; the last one at the end.
func (m Model) sentenceAt() (int, bool) {
	n := m.doc.WordCount()
	if n == 0 {
		return 0, false
	}
	return m.doc.SentenceOf(min(m.engine.Pos(), n-1))
}

// prevSentence is the start of the current sentence, or of the one before when
// already at a start.
func (m Model) prevSentence() int {
	pos := m.engine.Pos()
	s, ok := m.sentenceAt()
	if !ok {
		return pos
	}
	span, _ := m.doc.Sentence(s)
	if pos > span.Start || s == 0 {
		return span.Start
	}
	prev, _ := m.doc.Sentence(s - 1)
	return prev.Start
}

// nextSentence is the start of the next sentence, or the last word when there
// is none.
func (m Model) nextSentence() int {
	pos := m.engine.Pos()
	s, ok := m.sentenceAt()
	if !ok {
		return pos
	}
	if next, ok := m.doc.Sentence(s + 1); ok {
		return next.Start
	}
	return max(m.doc.WordCount()-1, 0)
}

// holdEvent feeds the detector and acts on its answer.
func (m Model) holdEvent(e hold.Event) (tea.Model, tea.Cmd) {
	return m.holdAct(m.hold.Feed(e))
}

func (m Model) holdAct(a hold.Action) (tea.Model, tea.Cmd) {
	switch a.Kind {
	case hold.Step:
		m.stop() // a hold takes over from auto-play
		m.stepWord(a.Dir)
	case hold.Stop:
		m.holdGen++
		return m, nil
	}
	if m.hold.Reading() && (a.Kind == hold.Step || a.Kind == hold.Begin) {
		cmd := m.holdSchedule(true)
		return m, cmd
	}
	return m, nil
}

// stepWord moves one word, staying on a word: reading never steps onto the
// end position.
func (m *Model) stepWord(d hold.Dir) bool {
	pos := m.engine.Pos()
	next := pos + 1
	if d == hold.Back {
		next = pos - 1
	}
	if next < 0 || next >= m.doc.WordCount() {
		return false
	}
	m.engine.Seek(next)
	return true
}

// endHold abandons a hold, for keys that take over.
func (m *Model) endHold() {
	m.hold.Reset()
	m.holdGen++
}

// holdSchedule waits for the next moment the hold loop has work: the time the
// current word is due to end, and without key release events also the next
// look at the detector's timeouts. fresh says the word was just stepped to, so
// its time starts now.
func (m *Model) holdSchedule(fresh bool) tea.Cmd {
	now := m.clock.Now()
	if fresh {
		m.nextStep = now.Add(m.engine.Delay(m.engine.Pos()))
	}
	wait := m.nextStep.Sub(now)
	if !m.protocol {
		wait = min(wait, pollEvery)
	}
	wait = max(wait, 0)
	m.holdGen++
	gen, clock := m.holdGen, m.clock
	return func() tea.Msg {
		t := clock.NewTimer(wait)
		<-t.C()
		return holdTickMsg{gen: gen}
	}
}

func (m Model) holdTick(msg holdTickMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.holdGen || !m.hold.Reading() {
		return m, nil
	}
	if a := m.hold.Tick(); a.Kind == hold.Stop {
		m.holdGen++
		return m, nil
	}
	if !m.clock.Now().Before(m.nextStep) {
		dir, _ := m.hold.Direction()
		if !m.stepWord(dir) {
			// at the first or last word: nothing more to read
			m.hold.Reset()
			m.holdGen++
			return m, nil
		}
		cmd := m.holdSchedule(true)
		return m, cmd
	}
	cmd := m.holdSchedule(false)
	return m, cmd
}

// keyboardEnhancements is what the reader asks the terminal for. Release events
// of plain letter keys only come with "all keys as escape codes", and then the
// typed text only with "associated text".
func keyboardEnhancements() tea.KeyboardEnhancements {
	return tea.KeyboardEnhancements{
		ReportEventTypes:           true,
		ReportAllKeysAsEscapeCodes: true,
		ReportAssociatedText:       true,
	}
}
