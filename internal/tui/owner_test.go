package tui

import (
	"testing"
	"time"
)

func TestMessagesOfAnotherModelAreIgnored(t *testing.T) {
	text := "one two three four five"
	a, ea, clk := newTest(t, text)
	b, eb, _ := newTest(t, text)

	a, cmd := send(t, a, space)
	b, _ = send(t, b, space)
	if !a.Playing() || !b.Playing() {
		t.Fatal("both should be playing")
	}
	if a.gen != b.gen {
		t.Fatal("the test needs both at one generation")
	}
	msg := finish(t, cmd, clk, 1, time.Second)

	b, _ = send(t, b, msg)
	if eb.Pos() != 0 {
		t.Errorf("b moved to %d on a's word", eb.Pos())
	}
	if !b.Playing() {
		t.Error("b stopped on a's message")
	}
	_, _ = send(t, a, msg)
	if ea.Pos() != 1 {
		t.Errorf("a at %d, want 1", ea.Pos())
	}
}

func TestSaveTickOfAnotherModelIsIgnored(t *testing.T) {
	var saved []int
	a, _, _ := newTest(t, "one two")
	_, other, _ := newTest(t, "one two")
	a.opts.Save = func(pos, wpm int) error { saved = append(saved, pos); return nil }
	a.engine.Seek(1)
	a, _ = send(t, a, saveTickMsg{owner: other})
	if len(saved) != 0 {
		t.Errorf("saved %v on a tick of another model", saved)
	}
	send(t, a, saveTickMsg{owner: a.engine})
	if len(saved) != 1 {
		t.Errorf("saved %v, want one save", saved)
	}
}
