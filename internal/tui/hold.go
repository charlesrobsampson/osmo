package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/keys/hold"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// pollEvery bounds how long a hold tick sleeps when the terminal reports no
// key release: the detector has to notice the silence that ends a hold.
const pollEvery = 20 * time.Millisecond

// holdTickMsg wakes the hold loop. gen says which hold it belongs to.
type holdTickMsg struct {
	owner *timing.Engine
	gen   int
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
	gen, clock, owner := m.holdGen, m.clock, m.engine
	return func() tea.Msg {
		t := clock.NewTimer(wait)
		<-t.C()
		return holdTickMsg{owner: owner, gen: gen}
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
		if _, atBlock := m.blockStop(); atBlock && m.inlineBlocks() {
			// The detector keeps the key as held, so its repeats do not start
			// another hold; only a new press steps off the block. The loop goes
			// on so a terminal without key release still sees the silence.
			cmd := m.holdSchedule(true)
			return m, cmd
		}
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

func init() {
	// The keys are read by the hold detector before the keymap sees them; the
	// no-ops are for the clash and dead-binding checks.
	nop := func(*Model) tea.Cmd { return nil }
	register(feature{name: "hold", actions: map[keys.Action]func(*Model) tea.Cmd{
		keys.HoldForward: nop,
		keys.HoldBack:    nop,
	}})
}
