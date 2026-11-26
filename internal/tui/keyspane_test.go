package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// keysScreen is a dash screen, tall enough to hold every row, on the Keys tab.
func keysScreen(t *testing.T) Model {
	t.Helper()
	m := toPreset(t, newPresetModel(t, 120, 120), "dash")
	m, _ = send(t, m, press('?'))
	return m
}

// paneRows is the keys pane as rows of the screen, without the frame.
func paneRows(t *testing.T, m Model) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(m.Render(), "\n") {
		if i := strings.Index(l, "|"); i >= 0 {
			out = append(out, strings.TrimRight(l[i+1:], " |"))
		}
	}
	return out
}

func label(a keys.Action) string { return strings.ReplaceAll(string(a), "_", " ") }

func TestKeysPaneShowsEveryBoundAction(t *testing.T) {
	m := keysScreen(t)
	screen := strings.Join(paneRows(t, m), "\n")
	for seq, act := range keys.Home() {
		if !strings.Contains(screen, label(act)) {
			t.Errorf("action %q (bound to %q) missing:\n%s", act, seq, screen)
		}
		if !strings.Contains(screen, seq) {
			t.Errorf("key %q of %q missing:\n%s", seq, act, screen)
		}
	}
}

func TestKeysPaneGroupsByFeature(t *testing.T) {
	m := keysScreen(t)
	rows := paneRows(t, m)
	var starts []int
	headingOf := map[string]int{}
	for _, f := range keys.Registered() {
		at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, f.Name+":") })
		if at < 0 {
			t.Fatalf("no group %q:\n%s", f.Name, strings.Join(rows, "\n"))
		}
		headingOf[f.Name] = at
		starts = append(starts, at)
	}
	slices.Sort(starts)
	for _, f := range keys.Registered() {
		end := len(rows)
		if i := slices.Index(starts, headingOf[f.Name]); i+1 < len(starts) {
			end = starts[i+1]
		}
		group := strings.Join(rows[headingOf[f.Name]:end], "\n")
		for _, b := range f.Bindings {
			if !strings.Contains(group, label(b.Action)) {
				t.Errorf("%q not under %q:\n%s", b.Action, f.Name, strings.Join(rows, "\n"))
			}
		}
	}
}

func TestShortKeysPaneDropsGroupNames(t *testing.T) {
	m := keysScreen(t)
	got := strings.Join(m.keysLines(60, 3), "\n")
	if strings.Contains(got, ":") || !strings.Contains(got, "toggle keys") {
		t.Errorf("a three row pane should hold bindings, not group names:\n%s", got)
	}
}

func TestKeysPaneFollowsTheKeymap(t *testing.T) {
	tests := []struct {
		name    string
		edit    func(keys.Keymap)
		want    []string
		notWant []string
	}{
		{"rebound", func(km keys.Keymap) { delete(km, "space"); km["p"] = keys.PlayPause }, []string{"p play pause"}, []string{"space"}},
		{"unbound", func(km keys.Keymap) { delete(km, "f") }, nil, []string{"faster"}},
		{"custom action", func(km keys.Keymap) { km["x"] = "frobnicate" }, []string{"other:", "x frobnicate"}, nil},
		{"two keys one entry", func(km keys.Keymap) {}, []string{"q or ctrl+c quit"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := keysScreen(t)
			km := keys.Home()
			tc.edit(km)
			m = m.WithKeymap(km)
			screen := strings.Join(paneRows(t, m), "\n")
			for _, w := range tc.want {
				if !strings.Contains(screen, w) {
					t.Errorf("%q missing:\n%s", w, screen)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(screen, w) {
					t.Errorf("%q still shown:\n%s", w, screen)
				}
			}
		})
	}
}

func TestKeysRowShowsRebinding(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "guided")
	km := keys.Home()
	delete(km, "?")
	km["!"] = keys.ToggleKeys
	m = m.WithKeymap(km)
	if got := m.Render(); !strings.Contains(got, "! toggle keys") || strings.Contains(got, "? toggle keys") {
		t.Errorf("rebinding not shown in the keys row:\n%s", got)
	}
}

func TestKeysPaneFitsItsWidth(t *testing.T) {
	m := keysScreen(t)
	for _, w := range []int{10, 24, 40, 80} {
		for _, rows := range []int{1, 3, 50} {
			lines := m.keysLines(w, rows)
			if len(lines) != rows {
				t.Fatalf("%d rows asked, %d given", rows, len(lines))
			}
			for _, l := range lines {
				if cellWidth(l) != w {
					t.Errorf("width %d: line %q is %d cells", w, l, cellWidth(l))
				}
			}
			if rows == 50 && !strings.Contains(lines[0], ":") {
				t.Errorf("width %d: first row %q does not start a group", w, lines[0])
			}
		}
	}
}
