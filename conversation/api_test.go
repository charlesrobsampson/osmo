package conversation_test

import (
	"bytes"
	"flag"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/api.golden")

const importPath = "github.com/charlesrobsampson/osmo/conversation"

func parsePackage(t *testing.T, fset *token.FileSet) *ast.Package {
	t.Helper()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("%d packages, want 1", len(pkgs))
	}
	for _, p := range pkgs {
		return p
	}
	return nil
}

// TestPublicAPIGolden fails when the exported surface of conversation changes. After
// an intended change, run it with -update and review the diff.
func TestPublicAPIGolden(t *testing.T) {
	fset := token.NewFileSet()
	d := doc.New(parsePackage(t, fset), importPath, 0)
	var out bytes.Buffer
	out.WriteString("package " + d.ImportPath + "\n\n")
	var decls []ast.Decl
	add := func(ds ...*ast.GenDecl) {
		for _, g := range ds {
			decls = append(decls, g)
		}
	}
	for _, c := range d.Consts {
		add(c.Decl)
	}
	for _, v := range d.Vars {
		add(v.Decl)
	}
	for _, f := range d.Funcs {
		decls = append(decls, f.Decl)
	}
	for _, ty := range d.Types {
		add(ty.Decl)
		for _, c := range ty.Consts {
			add(c.Decl)
		}
		for _, f := range ty.Funcs {
			decls = append(decls, f.Decl)
		}
		for _, m := range ty.Methods {
			decls = append(decls, m.Decl)
		}
	}
	for _, decl := range decls {
		ast.Inspect(decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GenDecl:
				n.Doc = nil
			case *ast.FuncDecl:
				n.Doc, n.Body = nil, nil
			case *ast.TypeSpec:
				n.Doc, n.Comment = nil, nil
			case *ast.ValueSpec:
				n.Doc, n.Comment = nil, nil
			case *ast.Field:
				n.Doc, n.Comment = nil, nil
			}
			return true
		})
		if err := printer.Fprint(&out, fset, decl); err != nil {
			t.Fatal(err)
		}
		out.WriteString("\n\n")
	}
	golden := filepath.Join("testdata", "api.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, out.Bytes()) {
		wantLines, gotLines := strings.Split(string(want), "\n"), strings.Split(out.String(), "\n")
		for i := range max(len(wantLines), len(gotLines)) {
			if i >= len(wantLines) || i >= len(gotLines) || wantLines[i] != gotLines[i] {
				t.Fatalf("the public API changed at line %d of testdata/api.golden; if that is intended, run `go test ./conversation -run TestPublicAPIGolden -update` and review the diff\n golden: %q\n    now: %q",
					i+1, lineAt(wantLines, i), lineAt(gotLines, i))
			}
		}
	}
}

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(end)"
}

// TestImportsStayOffTheProgram keeps the component away from the commands and
// from the styling library, so no public type carries a lipgloss one.
func TestImportsStayOffTheProgram(t *testing.T) {
	forbidden := []string{"github.com/charlesrobsampson/osmo/cmd", "charm.land/lipgloss"}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			for _, bad := range forbidden {
				if strings.HasPrefix(path, bad) {
					t.Errorf("%s imports %s", f, path)
				}
			}
		}
	}
	golden, err := os.ReadFile(filepath.Join("testdata", "api.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(golden), "lipgloss") || strings.Contains(string(golden), "internal/") {
		t.Error("the public surface mentions lipgloss or an internal package")
	}
}
