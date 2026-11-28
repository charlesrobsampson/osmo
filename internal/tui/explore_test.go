package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// exploreHost is a host that records the round trip it was asked for.
type exploreHost struct {
	asked []Return
	err   error
}

func (h *exploreHost) explore(r Return) (tea.Cmd, error) {
	if h.err != nil {
		return nil, h.err
	}
	h.asked = append(h.asked, r)
	return tea.Quit, nil
}

func TestExploreLeavesForTheExplorerAfterSavingThePlace(t *testing.T) {
	tests := []struct {
		name string
		do   func(*testing.T, Model) (Model, tea.Cmd)
	}{
		{"key", func(t *testing.T, m Model) (Model, tea.Cmd) { return send(t, m, press('E')) }},
		{":explore", func(t *testing.T, m Model) (Model, tea.Cmd) { return command(t, m, "explore") }},
		{":Ex", func(t *testing.T, m Model) (Model, tea.Cmd) { return command(t, m, "Ex") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host := &exploreHost{}
			var saved [][2]int
			m := titled(t, 80, 10, Options{
				Path:    "/docs/a.md",
				Explore: host.explore,
				Save:    func(pos, wpm int) error { saved = append(saved, [2]int{pos, wpm}); return nil },
			})
			m.engine.Seek(3)
			_, cmd := tt.do(t, m)
			if cmd == nil {
				t.Fatal("no command: the program would not leave the reader")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Errorf("command gave %T, want the host's quit", cmd())
			}
			if len(host.asked) != 1 || host.asked[0].Path != "/docs/a.md" {
				t.Fatalf("host asked %+v, want one trip for /docs/a.md", host.asked)
			}
			if len(saved) != 1 || saved[0][0] != 3 {
				t.Errorf("saved %v before leaving, want the position 3", saved)
			}
		})
	}
}

func TestExploreWithoutAHostSaysSo(t *testing.T) {
	tests := []struct {
		name string
		opts Options
		want string
	}{
		{"no host", Options{Path: "/docs/a.md"}, "no file explorer"},
		{"host refuses", Options{Path: "/docs/a.md", Explore: (&exploreHost{err: errNoFolder}).explore}, "no folder"},
	}
	for _, tt := range tests {
		for _, how := range []string{"key", "command"} {
			t.Run(tt.name+" "+how, func(t *testing.T) {
				m := titled(t, 80, 10, tt.opts)
				var cmd tea.Cmd
				if how == "key" {
					m, cmd = send(t, m, press('E'))
				} else {
					m, cmd = command(t, m, "explore")
				}
				if cmd != nil {
					t.Error("the reader asked to leave")
				}
				if got := message(m); !strings.Contains(got, tt.want) {
					t.Errorf("message %q, want it to say %q", got, tt.want)
				}
			})
		}
	}
}

type noFolder struct{}

func (noFolder) Error() string { return "this document has no folder" }

var errNoFolder = noFolder{}

func TestReturnedSessionKeepsUnsavedChanges(t *testing.T) {
	host := &exploreHost{}
	fs := newFileSettings()
	opts := Options{Path: "/docs/a.md", Settings: fs, Explore: host.explore}
	m := titled(t, 80, 10, opts)
	m, _ = command(t, m, "map explore x")
	m, _ = send(t, m, press('t'))
	m, _ = command(t, m, "move tree right")
	before := treeRows(m.Render())
	m, _ = send(t, m, press('x'))
	if len(host.asked) != 1 {
		t.Fatalf("x asked the host %d times, want 1", len(host.asked))
	}

	back := titled(t, 80, 10, opts).WithSession(host.asked[0].Session)
	if got := treeRows(back.Render()); got != before {
		t.Errorf("the tree after the round trip is not where it was moved:\n%s\nwant:\n%s", got, before)
	}
	back, _ = send(t, back, press('x'))
	if len(host.asked) != 2 {
		t.Error("the remapped key is gone after the round trip")
	}
	if _, cmd := send(t, back, press('q')); cmd != nil {
		t.Error("quit went through: the unsaved change was forgotten")
	}
	if len(fs.saves) != 0 {
		t.Errorf("the round trip wrote the config: %v", fs.saves)
	}
}

// treeRows is the screen's rows that carry the tree, whichever side has the
// keys.
func treeRows(screen string) string {
	var rows []string
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, "- ") {
			rows = append(rows, line)
		}
	}
	return strings.Join(rows, "\n")
}
