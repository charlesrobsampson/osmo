package tui

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// keysScreen is a dash screen, tall enough to hold every row clear of the reader's word, on the Keys tab.
func keysScreen(t *testing.T) Model {
	t.Helper()
	m := toPreset(t, newPresetModel(t, 120, 200), "dash")
	m, _ = send(t, m, press('K'))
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

// entryTokens is each entry of the pane as one cell of text, without the group
// name that starts a row.
func entryTokens(rows []string) []string {
	var out []string
	for _, r := range rows {
		if strings.HasPrefix(strings.TrimSpace(r), "Stats ") {
			continue // the tab header
		}
		if i := strings.Index(r, ":  "); i >= 0 && !strings.Contains(r[:i], " ") {
			r = r[i+1:]
		} else if i := strings.Index(r, ":"); i == len(r)-1 {
			continue
		}
		for _, cell := range strings.Split(r, "  ") {
			if cell = strings.TrimSpace(cell); cell != "" {
				out = append(out, cell)
			}
		}
	}
	return out
}

// wantEntries is what km should list: one token per action, keys shortest first.
func wantEntries(km keys.Keymap) []string {
	byAction := map[keys.Action][]string{}
	for seq, act := range km {
		byAction[act] = append(byAction[act], seq)
	}
	var out []string
	for act, seqs := range byAction {
		slices.SortFunc(seqs, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
		out = append(out, strings.Join(seqs, " or ")+" "+label(act))
	}
	return out
}

func TestKeysPaneShowsEveryBoundAction(t *testing.T) {
	m := keysScreen(t)
	rows := paneRows(t, m)
	tokens := entryTokens(rows)
	for _, want := range wantEntries(keys.Home()) {
		if !slices.Contains(tokens, want) {
			t.Errorf("entry %q missing:\n%s", want, strings.Join(rows, "\n"))
		}
	}
	if len(tokens) != len(wantEntries(keys.Home())) {
		t.Errorf("%d entries shown, keymap has %d:\n%s", len(tokens), len(wantEntries(keys.Home())), strings.Join(rows, "\n"))
	}
}

func TestKeysPaneGroupsByFeature(t *testing.T) {
	m := keysScreen(t)
	km := keys.Home()
	km["u"] = "frobnicate"
	rows := paneRows(t, m.WithKeymap(km))
	var names []string
	for _, f := range keys.Registered() {
		names = append(names, f.Name)
	}
	names = append(names, otherGroup)

	prev := -1
	for i, name := range names {
		at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, name+":") })
		if at <= prev {
			t.Fatalf("group %q at row %d, after row %d (want %v in order):\n%s", name, at, prev, names, strings.Join(rows, "\n"))
		}
		end := len(rows)
		if i+1 < len(names) {
			end = slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, names[i+1]+":") })
		}
		group := entryTokens(rows[at:end])
		for _, b := range keys.Registered()[min(i, len(names)-2)].Bindings {
			if name != otherGroup && !slices.ContainsFunc(group, func(e string) bool { return strings.HasSuffix(e, " "+label(b.Action)) }) {
				t.Errorf("%q not under %q: %v", b.Action, name, group)
			}
		}
		prev = at
	}
	if last := entryTokens(rows[prev:]); !slices.Contains(last, "u frobnicate") {
		t.Errorf("custom action not in the last group: %v", last)
	}
}

func TestShortKeysPaneKeepsGroupsAndCutsTheLast(t *testing.T) {
	m := keysScreen(t)
	got := strings.Join(m.keysLines(80, 2), "\n")
	for _, want := range []string{"copy:", "core:", "q or ctrl+c quit"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing from a two row pane:\n%s", want, got)
		}
	}
	if strings.Contains(got, "presets:") {
		t.Errorf("the last groups should be cut:\n%s", got)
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
		{"custom action", func(km keys.Keymap) { km["u"] = "frobnicate" }, []string{"other:", "u frobnicate"}, nil},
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

func TestKeysRowPointsToTheHelpKey(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 24), "guided")
	if got := m.Render(); !strings.Contains(got, "? for all keys") {
		t.Errorf("hint missing from the keys row:\n%s", got)
	}
	km := keys.Home()
	delete(km, "?")
	km["F1"] = keys.Help
	m = m.WithKeymap(km)
	if got := m.Render(); !strings.Contains(got, "F1 for all keys") || strings.Contains(got, "? for all keys") {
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
			if rows == 50 && !strings.HasPrefix(lines[0], "copy:") {
				t.Errorf("width %d: first row %q does not start the first group", w, lines[0])
			}
			if rows == 1 && !strings.HasPrefix(lines[0], "copy:") {
				t.Errorf("width %d: a one row pane starts with %q, want the first group", w, lines[0])
			}
		}
	}
}

func TestTallKeysTabShowsToggleKeys(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 80, 90), "dash")
	m, _ = send(t, m, press('K'))
	if got := m.Render(); !strings.Contains(got, "toggle keys") {
		t.Errorf("toggle keys missing from the Keys tab of a 90 row screen:\n%s", got)
	}
}
