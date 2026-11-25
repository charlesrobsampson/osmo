package timing

import (
	"sort"
	"sync"
	"time"
)

// FakeClock is a Clock that only moves when told to. It is for tests, here and
// in the packages that use the engine.
//
// A manual clock (NewFakeClock) fires a timer when Advance reaches it. An auto
// clock (NewAutoClock) fires every timer at once and moves its time forward by the
// timer's duration, so code that waits never blocks and the elapsed time is
// exactly the sum of the waits.
type FakeClock struct {
	mu      sync.Mutex
	cond    *sync.Cond
	now     time.Time
	auto    bool
	created int
	timers  []*fakeTimer
}

type fakeTimer struct {
	c        *FakeClock
	at       time.Time
	ch       chan time.Time
	stopped  bool
	finished bool
}

var fakeEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// NewFakeClock returns a manual clock.
func NewFakeClock() *FakeClock {
	c := &FakeClock{now: fakeEpoch}
	c.cond = sync.NewCond(&c.mu)
	return c
}

// NewAutoClock returns a clock whose timers fire as soon as they are made.
func NewAutoClock() *FakeClock {
	c := NewFakeClock()
	c.auto = true
	return c
}

func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Elapsed is the time that has passed since the clock was made.
func (c *FakeClock) Elapsed() time.Duration { return c.Now().Sub(fakeEpoch) }

func (c *FakeClock) NewTimer(d time.Duration) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{c: c, ch: make(chan time.Time, 1)}
	c.created++
	if d < 0 {
		d = 0
	}
	if c.auto {
		c.now = c.now.Add(d)
		t.at = c.now
		t.finished = true
		t.ch <- c.now
	} else {
		t.at = c.now.Add(d)
		if d == 0 {
			t.finished = true
			t.ch <- c.now
		} else {
			c.timers = append(c.timers, t)
		}
	}
	c.cond.Broadcast()
	return t
}

// Advance moves the clock forward by d and fires the timers that fall due.
func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	keep := c.timers[:0]
	for _, t := range c.timers {
		switch {
		case t.stopped:
		case !t.at.After(c.now):
			t.finished = true
			t.ch <- c.now
		default:
			keep = append(keep, t)
		}
	}
	c.timers = keep
}

// WaitCreated blocks until at least n timers have been made in all.
func (c *FakeClock) WaitCreated(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.created < n {
		c.cond.Wait()
	}
}

// Pending lists how long each live timer still has to run, soonest first.
func (c *FakeClock) Pending() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []time.Duration
	for _, t := range c.timers {
		if !t.stopped && !t.finished {
			out = append(out, t.at.Sub(c.now))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }

func (t *fakeTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	was := !t.stopped && !t.finished
	t.stopped = true
	return was
}
