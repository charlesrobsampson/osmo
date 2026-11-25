package hold

import (
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (f *fakeClock) Now() time.Time          { return f.t }
func (f *fakeClock) Advance(d time.Duration) { f.t = f.t.Add(d) }

func newFake() *fakeClock { return &fakeClock{t: time.Unix(1000, 0)} }

func cfg(protocol bool) Config {
	return Config{Forward: 'j', Back: 'k', Protocol: protocol, Timeout: 120 * time.Millisecond, StartGap: 600 * time.Millisecond}
}

func press(k rune) Event   { return Event{Key: k, Kind: Press} }
func repeat(k rune) Event  { return Event{Key: k, Kind: Repeat} }
func release(k rune) Event { return Event{Key: k, Kind: Release} }

func expect(t *testing.T, got, want Action) {
	t.Helper()
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestHeuristicTapReadsOneWord(t *testing.T) {
	c := newFake()
	h := New(cfg(false), c)
	expect(t, h.Feed(press('j')), Action{Step, Forward})
	if h.Reading() {
		t.Fatal("a tap must not start continuous reading")
	}
	c.Advance(700 * time.Millisecond)
	expect(t, h.Tick(), Action{})
	if h.Reading() {
		t.Fatal("still reading after tap")
	}
	// A new tap after the gap is a fresh step.
	expect(t, h.Feed(press('j')), Action{Step, Forward})
}

func TestHeuristicHoldAndTimeoutRelease(t *testing.T) {
	c := newFake()
	h := New(cfg(false), c)
	expect(t, h.Feed(press('j')), Action{Step, Forward})
	c.Advance(400 * time.Millisecond) // OS repeat delay
	expect(t, h.Tick(), Action{})
	expect(t, h.Feed(press('j')), Action{Begin, Forward}) // first repeat; bytes look like presses
	if !h.Reading() {
		t.Fatal("expected reading")
	}
	for i := 0; i < 5; i++ {
		c.Advance(40 * time.Millisecond)
		expect(t, h.Feed(press('j')), Action{})
		expect(t, h.Tick(), Action{})
	}
	c.Advance(119 * time.Millisecond)
	expect(t, h.Tick(), Action{})
	c.Advance(1 * time.Millisecond)
	expect(t, h.Tick(), Action{Stop, Forward})
	if h.Reading() {
		t.Fatal("still reading after timeout")
	}
}

func TestHeuristicRepeatDelayGap(t *testing.T) {
	c := newFake()
	h := New(cfg(false), c)
	h.Feed(press('j'))
	// 500ms of silence is longer than Timeout but inside StartGap: no stop, no hold.
	c.Advance(500 * time.Millisecond)
	expect(t, h.Tick(), Action{})
	expect(t, h.Feed(repeat('j')), Action{Begin, Forward})
	// Once repeating, the short timeout applies, not StartGap.
	c.Advance(130 * time.Millisecond)
	expect(t, h.Tick(), Action{Stop, Forward})
}

func TestProtocolHoldAndRelease(t *testing.T) {
	c := newFake()
	h := New(cfg(true), c)
	expect(t, h.Feed(press('j')), Action{Step, Forward})
	if !h.Reading() {
		t.Fatal("protocol press starts reading")
	}
	// Long silence between repeats must not stop a protocol hold.
	c.Advance(1500 * time.Millisecond)
	expect(t, h.Tick(), Action{})
	expect(t, h.Feed(repeat('j')), Action{})
	if !h.Reading() {
		t.Fatal("should still read")
	}
	expect(t, h.Feed(release('j')), Action{Stop, Forward})
	if h.Reading() {
		t.Fatal("release must stop")
	}
}

func TestProtocolTap(t *testing.T) {
	h := New(cfg(true), newFake())
	expect(t, h.Feed(press('k')), Action{Step, Back})
	expect(t, h.Feed(release('k')), Action{Stop, Back})
}

func TestDirectionChange(t *testing.T) {
	for _, protocol := range []bool{true, false} {
		c := newFake()
		h := New(cfg(protocol), c)
		h.Feed(press('j'))
		c.Advance(300 * time.Millisecond)
		h.Feed(repeat('j'))
		h.Feed(repeat('j'))
		if !h.Reading() {
			t.Fatalf("protocol=%v: not reading before change", protocol)
		}
		expect(t, h.Feed(press('k')), Action{Step, Back})
		if d, _ := h.Direction(); d != Back {
			t.Fatalf("protocol=%v: direction not switched", protocol)
		}
		if !h.Reading() {
			t.Fatalf("protocol=%v: the new direction must keep reading", protocol)
		}
		// Late release of the old key must not stop the new direction.
		expect(t, h.Feed(release('j')), Action{})
		if !h.Reading() {
			t.Fatalf("protocol=%v: late release stopped reading", protocol)
		}
		if !protocol {
			c.Advance(40 * time.Millisecond)
			expect(t, h.Feed(press('k')), Action{})
			c.Advance(130 * time.Millisecond)
			expect(t, h.Tick(), Action{Stop, Back})
		} else {
			expect(t, h.Feed(release('k')), Action{Stop, Back})
		}
		if h.Reading() {
			t.Fatalf("protocol=%v: still reading at the end", protocol)
		}
	}
}

func TestModifiedKeysIgnored(t *testing.T) {
	for _, m := range []Mods{Shift, Alt, Ctrl, Super} {
		h := New(cfg(true), newFake())
		expect(t, h.Feed(Event{Key: 'j', Kind: Press, Mods: m}), Action{})
		if h.Reading() {
			t.Fatalf("mods %d started reading", m)
		}
	}
}

func TestModifiedReleaseStopsHold(t *testing.T) {
	c := newFake()
	h := New(cfg(true), c)
	h.Feed(press('j'))
	c.Advance(1500 * time.Millisecond)
	expect(t, h.Feed(Event{Key: 'j', Kind: Repeat, Mods: Shift}), Action{})
	c.Advance(1500 * time.Millisecond)
	expect(t, h.Tick(), Action{}) // the modified repeat kept the hold alive
	expect(t, h.Feed(Event{Key: 'j', Kind: Release, Mods: Shift}), Action{Stop, Forward})
	if h.Reading() {
		t.Fatal("still reading")
	}
	// A modified release of another key is ignored.
	h.Feed(press('j'))
	expect(t, h.Feed(Event{Key: 'k', Kind: Release, Mods: Ctrl}), Action{})
}

func TestProtocolMaxSilence(t *testing.T) {
	c := newFake()
	h := New(cfg(true), c)
	h.Feed(press('j'))
	c.Advance(1900 * time.Millisecond)
	expect(t, h.Tick(), Action{})
	c.Advance(100 * time.Millisecond)
	expect(t, h.Tick(), Action{Stop, Forward})
	if h.Reading() {
		t.Fatal("lost release must stop reading")
	}
	// Repeats keep the hold alive.
	h.Feed(press('j'))
	for i := 0; i < 10; i++ {
		c.Advance(1500 * time.Millisecond)
		h.Feed(repeat('j'))
		expect(t, h.Tick(), Action{})
	}
	// Disabled.
	c2 := newFake()
	cf := cfg(true)
	cf.MaxSilence = -1
	h2 := New(cf, c2)
	h2.Feed(press('j'))
	c2.Advance(time.Hour)
	expect(t, h2.Tick(), Action{})
}

func TestReset(t *testing.T) {
	h := New(cfg(true), newFake())
	expect(t, h.Reset(), Action{})
	h.Feed(press('k'))
	expect(t, h.Reset(), Action{Stop, Back})
	if h.Reading() {
		t.Fatal("reading after reset")
	}
}

func TestProtocolDirectionChangeThenRelease(t *testing.T) {
	h := New(cfg(true), newFake())
	h.Feed(press('j'))
	h.Feed(press('k'))
	h.Feed(release('j'))
	expect(t, h.Feed(release('k')), Action{Stop, Back})
}

func TestOtherKeysIgnored(t *testing.T) {
	h := New(cfg(true), newFake())
	expect(t, h.Feed(press('x')), Action{})
	if h.Reading() {
		t.Fatal("other key started reading")
	}
}

func TestDefaults(t *testing.T) {
	h := New(Config{}, newFake())
	if h.cfg.MaxSilence <= 0 || h.cfg.Timeout <= 0 || h.cfg.StartGap <= h.cfg.Timeout || h.cfg.Forward != 'j' || h.cfg.Back != 'k' {
		t.Fatalf("bad defaults %+v", h.cfg)
	}
}
