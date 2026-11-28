package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The program reads through the public reader, so the explorer is the only
// screen it builds from the internal tui package.
func TestTheProgramReadsThroughThePublicPackages(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	imports := map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			imports[strings.Trim(imp.Path.Value, `"`)] = true
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "tui" {
				switch sel.Sel.Name {
				case "New", "Model":
					t.Errorf("%s uses tui.%s: reading goes through reader", name, sel.Sel.Name)
				}
			}
			if sel.Sel.Name == "WithKeymap" || sel.Sel.Name == "WithSession" {
				t.Errorf("%s calls %s on the internal model: reading goes through reader", name, sel.Sel.Name)
			}
			return true
		})
	}
	for _, want := range []string{"doc", "edit", "reader"} {
		if path := "github.com/charlesrobsampson/osmo/" + want; !imports[path] {
			t.Errorf("cmd/osmo does not import %s", path)
		}
	}
}

// quitsAfter runs what cmd asks for, as the runtime would, and says whether
// the program quit.
func quitsAfter(m tea.Model, cmd tea.Cmd) bool {
	queue := []tea.Cmd{cmd}
	// A reader that plays keeps asking for the next word, so the run is bounded.
	for steps := 0; len(queue) > 0 && steps < 20; steps++ {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			queue = append(msg, queue...)
		case tea.QuitMsg:
			return true
		default:
			var next tea.Cmd
			m, next = m.Update(msg)
			queue = append([]tea.Cmd{next}, queue...)
		}
	}
	return false
}

func TestQuitEndsTheProgramNotJustTheReader(t *testing.T) {
	tests := []struct {
		name string
		keys []tea.Msg
	}{
		{"q", []tea.Msg{quit}},
		{"colon q", line("q")},
		{"colon x", line("x")},
		{"colon q bang", line("q!")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(map[string]string{"TERM": "xterm"}, true)
			var out, errb strings.Builder
			if code := runWith([]string{write(t, "a.md", "# A\n\nsome words\n")}, &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			m, _ := f.started.Update(tea.WindowSizeMsg{Width: 60, Height: 9})
			for _, k := range tt.keys[:len(tt.keys)-1] {
				m, _ = m.Update(k)
			}
			_, cmd := m.Update(tt.keys[len(tt.keys)-1])
			if !quitsAfter(m, cmd) {
				t.Error("the program did not quit")
			}
		})
	}
}
