package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

var updateScripted = flag.Bool("update-scripted", false, "rewrite the recorded scripted screens")

// step is keys sent to the screen the program started, after which the screen
// is recorded under name.
type step struct {
	name string
	keys []tea.Msg
}

func typedLine(s string) []tea.Msg { return line(s) }

// scripted is a scripted run of the program: the files it reads, the config it
// finds, the arguments, and the steps to take on each screen it starts, in order.
type scripted struct {
	name    string
	files   map[string]string
	config  string
	args    []string // the document is appended unless open is empty
	open    string
	env     map[string]string
	screens [][]step
	reply   string // text the fake editor writes
}

var tempPath = regexp.MustCompile(`/[^ \n]*TestScripted[^ \n]*`)

const (
	sessionWidth  = 80
	sessionHeight = 24
)

// record sends msgs the way the runtime would, running what comes of them, and
// returns the screen with the settings it asks the terminal for.
func record(t *testing.T, m tea.Model, msgs ...tea.Msg) (tea.Model, string) {
	t.Helper()
	queue := make([]tea.Cmd, 0, len(msgs))
	for _, k := range msgs {
		queue = append(queue, func() tea.Msg { return k })
	}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		msg := c()
		if batch, ok := msg.(tea.BatchMsg); ok {
			queue = append(batch, queue...)
			continue
		}
		var next tea.Cmd
		m, next = m.Update(msg)
		queue = append([]tea.Cmd{next}, queue...)
	}
	v := m.View()
	return m, fmt.Sprintf("alt=%v mouse=%v keyboard=%+v\n%s\n", v.AltScreen, v.MouseMode, v.KeyboardEnhancements, v.Content)
}

func runScripted(t *testing.T, s scripted) string {
	t.Helper()
	cfgDir := t.TempDir()
	dir := filepath.Join(t.TempDir(), "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range s.files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if s.config != "" {
		if err := os.MkdirAll(filepath.Join(cfgDir, "osmo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "osmo", "config.json"), []byte(s.config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vars := map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": cfgDir}
	for k, v := range s.env {
		vars[k] = v
	}
	f := newFakeEnv(vars, true)
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	f.env.clock = timing.NewAutoClock()
	f.env.edit = func(req edit.Request) tea.Cmd {
		return func() tea.Msg { return edittea.DoneMsg{Result: edit.Result{Text: s.reply}} }
	}
	var log strings.Builder
	f.env.start = func(m tea.Model, _ io.Reader) error {
		n := f.runs
		f.runs++
		fmt.Fprintf(&log, "== screen %d\n", n)
		m, first := record(t, m, tea.WindowSizeMsg{Width: sessionWidth, Height: sessionHeight})
		fmt.Fprintf(&log, "-- start\n%s", first)
		if n >= len(s.screens) {
			return nil
		}
		for _, st := range s.screens[n] {
			var v string
			m, v = record(t, m, st.keys...)
			fmt.Fprintf(&log, "-- %s\n%s", st.name, v)
		}
		return nil
	}
	args := append([]string(nil), s.args...)
	if s.open != "" {
		args = append(args, filepath.Join(dir, s.open))
	}
	var out, errb bytes.Buffer
	if code := runWith(args, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		real = dir
	}
	lines := strings.Split(log.String(), "\n")
	for i, l := range lines {
		// A path's length changes the padding after it.
		l = strings.TrimRight(l, " ")
		if head, shown, ok := strings.Cut(l, "show: text  "); ok {
			// The explorer's title is the folder cut to the width, so how much
			// of it shows depends on where the system keeps temporary files. It
			// must still be the start of the folder the document is in.
			if shown = strings.TrimSuffix(shown, "…"); shown != "" && (strings.HasPrefix(dir, shown) || strings.HasPrefix(real, shown)) {
				l = head + "show: text  DIR"
			}
		}
		lines[i] = l
	}
	text := strings.NewReplacer(dir, "DIR", real, "DIR", cfgDir, "CFG").Replace(strings.Join(lines, "\n"))
	return tempPath.ReplaceAllString(text, "TMP")
}

const (
	sessionDoc  = "# Alpha\n\nfirst second third fourth fifth sixth seventh eighth.\n\n## Beta\n\nuno dos tres cuatro cinco seis siete ocho.\n\n## Gamma\n\nred green blue yellow orange purple.\n"
	sessionTalk = "=== user ===\nCan you remove the cache?\n\n=== agent id=a1 decision ===\nIt holds two gigabytes. Shall I delete it?\n"
)

func TestScriptedSessions(t *testing.T) {
	blocks, err := os.ReadFile(filepath.Join("..", "..", "testdata", "blocks.md"))
	if err != nil {
		t.Fatal(err)
	}
	next := func(n int) []tea.Msg { return repeat(ch('l'), n) }
	sessions := []scripted{
		{
			name: "reading", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			screens: [][]step{{
				{"three sentences on", next(3)},
				{"one back", []tea.Msg{ch('h')}},
				{"next sentence", next(1)},
				{"next heading", []tea.Msg{ch('e')}},
				{"bottom", []tea.Msg{ch('G')}},
				{"top", []tea.Msg{ch('g'), ch('g')}},
			}},
		},
		{
			name: "reading with color and mouse", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			env:     map[string]string{"NO_COLOR": ""},
			screens: [][]step{{{"two words on", next(2)}}},
		},
		{
			name: "plain terminal", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			env:     map[string]string{"TERM": "dumb"},
			screens: [][]step{{{"two words on", next(2)}}},
		},
		{
			name: "tree", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			screens: [][]step{{
				{"tree open", []tea.Msg{ch('t')}},
				{"tree down", []tea.Msg{ch('j')}},
				{"tree enter", []tea.Msg{enter}},
			}},
		},
		{
			name: "search", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			screens: [][]step{{
				{"search typed", append([]tea.Msg{ch('/')}, append(typedKeys("o"), enter)...)},
				{"next match", []tea.Msg{ch('n')}},
				{"previous match", []tea.Msg{ch('N')}},
			}},
		},
		{
			name: "blocks", open: "b.md", files: map[string]string{"b.md": string(blocks)},
			screens: [][]step{{
				{"1", next(1)}, {"2", next(1)}, {"3", next(1)}, {"4", next(1)}, {"5", next(1)},
				{"6", next(1)}, {"7", next(1)}, {"8", next(1)}, {"back 1", []tea.Msg{ch('h')}}, {"back 2", []tea.Msg{ch('h')}}, {"back 3", []tea.Msg{ch('h')}}, {"back 4", []tea.Msg{ch('h')}}, {"open table", []tea.Msg{enter}},
			}},
		},
		{
			name: "command line", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			screens: [][]step{{
				{"set wpm", typedLine("set wpm=450")},
				{"ask wpm", typedLine("set wpm?")},
				{"set mode", typedLine("set mode=line")},
				{"unknown command", typedLine("nonsense")},
				{"move tree", typedLine("move tree right")},
				{"help", []tea.Msg{ch('?')}},
			}},
		},
		{
			name: "marks and capital marks", open: "a.md", files: map[string]string{"a.md": sessionDoc, "b.md": "# Other\n\nuno dos tres\n"},
			screens: [][]step{{
				{"set mark", append(next(2), ch('m'), ch('a'))},
				{"move", next(2)},
				{"back to mark", []tea.Msg{ch(','), ch('a')}},
				{"set capital mark", []tea.Msg{ch('m'), ch('A')}},
			}},
		},
		{
			name: "explorer round trip", open: "a.md", files: map[string]string{"a.md": sessionDoc, "b.md": "# Other\n\nuno dos tres\n"},
			screens: [][]step{
				{{"words on", next(2)}, {"leave for the explorer", []tea.Msg{ch('E')}}},
				{{"explorer down", []tea.Msg{ch('j')}}, {"explorer back", []tea.Msg{esc}}},
				{{"words on again", next(1)}, {"explorer again", []tea.Msg{ch('E')}}},
				{{"pick the other", []tea.Msg{ch('j'), enter}}},
				{{"read the other", next(1)}},
			},
		},
		{
			name: "unsaved settings across the explorer", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			screens: [][]step{
				{{"change", append(append(typedLine("set colors.pivot=33"), ch('t')), append(typedLine("move tree right"), ch('E'))...)}},
				{{"back", []tea.Msg{esc}}},
				{{"still changed", append(typedLine("set colors.pivot?"), ch('t'))}},
			},
		},
		{
			name: "quit", open: "a.md", files: map[string]string{"a.md": sessionDoc},
			screens: [][]step{{{"quit key", []tea.Msg{ch('l'), quit}}}},
		},
		{
			name: "follow", args: []string{"--follow"}, open: "talk", files: map[string]string{"talk": sessionTalk},
			screens: [][]step{{
				{"on", next(1)},
				{"next turn", []tea.Msg{ch('e')}},
				{"tree", []tea.Msg{ch('t')}},
			}},
		},
		{
			name: "follow with a speaker label", args: []string{"--follow"}, open: "talk", files: map[string]string{"talk": sessionTalk},
			config:  `{"follow": {"speaker": "label"}}`,
			screens: [][]step{{{"on", next(2)}}},
		},
		{
			name: "reply", args: []string{"--follow"}, open: "talk", files: map[string]string{"talk": sessionTalk},
			reply:   "Yes, delete it.\n",
			screens: [][]step{{{"reply key", []tea.Msg{ch('a')}}, {"on", next(1)}}},
		},
		{
			name: "reply refused on a transcript", args: []string{"--follow"}, open: "talk",
			files:   map[string]string{"talk": `{"type":"user","uuid":"u1","message":{"content":"Fix the build"}}` + "\n"},
			screens: [][]step{{{"reply key", []tea.Msg{ch('a')}}}},
		},
	}
	for _, s := range sessions {
		t.Run(s.name, func(t *testing.T) {
			got := runScripted(t, s)
			golden := filepath.Join("testdata", "scripted", strings.ReplaceAll(s.name, " ", "-")+".txt")
			if *updateScripted {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("the screens changed from the recorded ones.\n--- want\n%s\n--- got\n%s", want, got)
			}
		})
	}
}

func repeat(m tea.Msg, n int) []tea.Msg {
	out := make([]tea.Msg, n)
	for i := range out {
		out[i] = m
	}
	return out
}

func typedKeys(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, ch(r))
	}
	return out
}
