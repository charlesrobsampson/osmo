package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/reader"
)

// settle runs cmd and feeds what comes back to the host, as the program would.
// A command that waits on a timer is left waiting.
func settle(t *testing.T, h tea.Model, cmd tea.Cmd) (tea.Model, []tea.Msg) {
	t.Helper()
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
		case <-time.After(40 * time.Millisecond):
			return h, seen
		}
	}
}

func press(t *testing.T, h tea.Model, key string) (tea.Model, []tea.Msg) {
	t.Helper()
	msg := tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	switch key {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	}
	h, cmd := h.Update(msg)
	return settle(t, h, cmd)
}

func TestListOpenReadAndComeBack(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"a.md": "# Alpha\n\none two three.\n",
		"b.md": "# Bravo\n\nfour five six.\n\n## Detail\n\nseven eight.\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")}
	var h tea.Model = newHost(files, reader.DirStore(filepath.Join(dir, "state")))
	h, _ = h.Update(tea.WindowSizeMsg{Width: 80, Height: 12})

	if view := h.View().Content; !strings.Contains(view, "a.md") || !strings.Contains(view, "b.md") {
		t.Fatalf("the list is missing a document:\n%s", view)
	}
	h, _ = press(t, h, "down")
	h, cmd := h.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	h, _ = settle(t, h, cmd)
	view := h.View().Content
	if !strings.Contains(view, "b › Bravo") {
		t.Errorf("no breadcrumb for the section in the pane:\n%s", view)
	}
	if !strings.Contains(view, "a.md") {
		t.Errorf("the list left while a document is open:\n%s", view)
	}
	if h.View().AltScreen != true {
		t.Error("the host owns the alternate screen")
	}

	h, _ = press(t, h, "e")
	if view := h.View().Content; !strings.Contains(view, "b › Detail") {
		t.Errorf("the breadcrumb did not follow the reader into Detail:\n%s", view)
	}

	h, seen := press(t, h, "q")
	for _, msg := range seen {
		if _, quit := msg.(tea.QuitMsg); quit {
			t.Fatal("q in the reader ended the program")
		}
	}
	if view := h.View().Content; strings.Contains(view, "Bravo") {
		t.Errorf("the pane stayed after the reader was done:\n%s", view)
	}

	_, cmd = h.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if _, quit := cmd().(tea.QuitMsg); !quit {
		t.Error("q on the list does not end the program")
	}
}

// The host puts its choices over the person's own osmo config, and keeps
// positions where osmo does.
func TestHostUsesTheUsersConfigAndSharesTheirPositions(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "a.md")
	if err := os.WriteFile(doc, []byte("# Alpha\n\none two three.\n\n## Beta\n\nfour five.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfg, []byte(`{"wpm": 450, "keys": {"bind": {"quit": ["Q"]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	user, err := reader.OptionsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	stateHome := filepath.Join(dir, "state")
	store := reader.UserStoreFrom(func(k string) string { return map[string]string{"XDG_STATE_HOME": stateHome}[k] }, nil)

	host := newHost([]string{doc}, store)
	host.user = user
	var h tea.Model = host
	h, _ = h.Update(tea.WindowSizeMsg{Width: 100, Height: 14})
	h, cmd := h.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	h, _ = settle(t, h, cmd)
	if view := h.View().Content; !strings.Contains(view, "450 wpm") {
		t.Errorf("the user's speed is not in the pane:\n%s", view)
	}
	h, _ = press(t, h, "e")
	h, _ = press(t, h, "Q")
	if strings.Contains(h.View().Content, "Alpha") {
		t.Errorf("the user's quit key did not close the reader:\n%s", h.View().Content)
	}

	if got, ok := store.Load(doc, 100); !ok || got.Pos == 0 {
		t.Errorf("no position kept for the document: %+v %v", got, ok)
	}
	if got := (&state.Store{Dir: filepath.Join(stateHome, "osmo")}).Load(doc, 100); got.Pos == 0 {
		t.Errorf("osmo's store does not see the position: %+v", got)
	}
}
