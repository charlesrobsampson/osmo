package main

import (
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/conversation"
)

// settle runs cmd and feeds what comes back to the host, as the program would,
// until nothing more arrives.
func settle(h tea.Model, cmd tea.Cmd) (tea.Model, []tea.Msg) {
	var seen []tea.Msg
	inbox := make(chan tea.Msg, 64)
	var start func(tea.Cmd)
	start = func(c tea.Cmd) {
		if c == nil {
			return
		}
		go func() {
			msg := c()
			if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
				for i := range v.Len() {
					start(v.Index(i).Interface().(tea.Cmd))
				}
				return
			}
			inbox <- msg
		}()
	}
	start(cmd)
	for {
		select {
		case msg := <-inbox:
			seen = append(seen, msg)
			var next tea.Cmd
			h, next = h.Update(msg)
			start(next)
		case <-time.After(60 * time.Millisecond):
			return h, seen
		}
	}
}

func press(h tea.Model, key string) (tea.Model, []tea.Msg) {
	msg := tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	switch key {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+d":
		msg = tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	}
	h, cmd := h.Update(msg)
	return settle(h, cmd)
}

func started(t *testing.T) tea.Model {
	t.Helper()
	var h tea.Model = newHost([]string{"Review the cache plan", "Rename the config keys"})
	h, _ = h.Update(tea.WindowSizeMsg{Width: 90, Height: 14})
	return h
}

func screen(h tea.Model) string { return h.View().Content }

func opened(t *testing.T, h tea.Model) host {
	t.Helper()
	return h.(host)
}

func TestOpeningAnItemSeedsTheConversation(t *testing.T) {
	h := started(t)
	h, _ = press(h, "j")
	h, _ = press(h, "enter")
	h, _ = settle(h, nil)
	if got := screen(h); !strings.Contains(got, "said") || !strings.Contains(got, "Rename") {
		t.Fatalf("the seed and the agent's answer are not in the pane:\n%s", got)
	}
	t.Cleanup(func() { opened(t, h).open.Close() })
}

func TestCtrlDSendsDoneAndTheHostClosesThePane(t *testing.T) {
	h := started(t)
	h, _ = press(h, "enter")
	var seen []tea.Msg
	h, seen = press(h, "ctrl+d")
	done := 0
	for _, m := range seen {
		switch m.(type) {
		case conversation.DoneMsg:
			done++
		case tea.QuitMsg:
			t.Fatal("the conversation ended the program")
		}
	}
	if done != 1 {
		t.Fatalf("saw %d DoneMsg, want 1: %v", done, seen)
	}
	if opened(t, h).open != nil {
		t.Error("the pane is still open after Done")
	}
	if got := screen(h); !strings.Contains(got, "conversation closed") {
		t.Errorf("the host did not say the conversation closed:\n%s", got)
	}
}

func TestTheHostKeepsItsKeysWhenTheConversationIsNotFocused(t *testing.T) {
	h := started(t)
	h, _ = press(h, "enter")
	h, _ = press(h, "tab") // the host takes the keys back
	if opened(t, h).open.Focused() {
		t.Fatal("tab did not move the keys to the list")
	}
	h, _ = press(h, "j")
	if opened(t, h).cursor != 1 {
		t.Errorf("cursor %d, want 1: j belongs to the host", opened(t, h).cursor)
	}
	h, seen := press(h, "ctrl+d")
	t.Cleanup(func() { opened(t, h).open.Close() })
	for _, m := range seen {
		if _, ok := m.(conversation.DoneMsg); ok {
			t.Fatal("an unfocused conversation answered ctrl+d")
		}
	}
	if opened(t, h).open == nil {
		t.Error("the pane closed without the keys")
	}
}

func TestTheHostsQuitKeyEndsTheProgramOnlyOutsideTheConversation(t *testing.T) {
	h := started(t)
	_, cmd := h.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd == nil || cmd() == nil {
		t.Fatal("q in the list should quit the program")
	}
	h, _ = press(h, "enter")
	h, cmd = h.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	h, seen := settle(h, cmd)
	for _, m := range seen {
		if _, ok := m.(tea.QuitMsg); ok {
			t.Fatal("q in the focused conversation quit the program")
		}
	}
	if opened(t, h).open != nil {
		t.Error("q in the focused conversation should send Done and close the pane")
	}
}
