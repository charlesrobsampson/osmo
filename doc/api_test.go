package doc_test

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
	"slices"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/api.golden")

// publicDirs maps each public package directory to its import path.
var publicDirs = map[string]string{".": "github.com/charlesrobsampson/osmo/doc", "convo": "github.com/charlesrobsampson/osmo/doc/convo"}

// publicOrder keeps the golden file in one order.
var publicOrder = []string{".", "convo"}

// parsePackage reads the non-test Go files of dir.
func parsePackage(t *testing.T, fset *token.FileSet, dir string) *ast.Package {
	t.Helper()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("%s has %d packages, want 1", dir, len(pkgs))
	}
	for _, p := range pkgs {
		return p
	}
	return nil
}

// TestPublicAPIGolden fails when the exported surface of doc and doc/convo
// changes. After an intended change, run it with -update and review the diff.
func TestPublicAPIGolden(t *testing.T) {
	var out bytes.Buffer
	for _, dir := range publicOrder {
		fset := token.NewFileSet()
		pkg := parsePackage(t, fset, dir)
		d := doc.New(pkg, publicDirs[dir], 0)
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
			for _, v := range ty.Vars {
				add(v.Decl)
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
	}
	golden := filepath.Join("testdata", "api.golden")
	if *update {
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
		for i := 0; i < max(len(wantLines), len(gotLines)); i++ {
			if i >= len(wantLines) || i >= len(gotLines) || wantLines[i] != gotLines[i] {
				t.Fatalf("the public API changed at line %d of testdata/api.golden; if that is intended, run `go test ./doc -run TestPublicAPIGolden -update` and review the diff\n golden: %q\n    now: %q",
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

// TestPublicPackagesStayOffTheScreen keeps doc and doc/convo free of the TUI,
// the commands, the terminal libraries, and the host's environment and files.
func TestPublicPackagesStayOffTheScreen(t *testing.T) {
	forbiddenImports := []string{
		"github.com/charlesrobsampson/osmo/internal/tui",
		"github.com/charlesrobsampson/osmo/cmd",
		"charm.land/",
		"github.com/charmbracelet/",
	}
	// Calls that reach the screen, the environment or the home directory.
	forbiddenCalls := []string{
		"os.Getenv", "os.LookupEnv", "os.Environ", "os.UserHomeDir", "os.UserConfigDir",
		"os.Stdout", "os.Stderr", "os.Stdin", "os.Exit", "fmt.Print", "fmt.Println", "fmt.Printf",
	}
	for dir := range publicDirs {
		fset := token.NewFileSet()
		for name, file := range parsePackage(t, fset, dir).Files {
			for _, imp := range file.Imports {
				path, _ := strconv.Unquote(imp.Path.Value)
				for _, bad := range forbiddenImports {
					if strings.HasPrefix(path, bad) {
						t.Errorf("%s imports %s", name, path)
					}
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && slices.Contains(forbiddenCalls, id.Name+"."+sel.Sel.Name) {
						t.Errorf("%s uses %s.%s", name, id.Name, sel.Sel.Name)
					}
				}
				return true
			})
		}
	}
}

// TestPublicPackagesHaveNoExportedMutableGlobals fails on an exported package-level
// variable that is not an error sentinel.
func TestPublicPackagesHaveNoExportedMutableGlobals(t *testing.T) {
	for dir := range publicDirs {
		fset := token.NewFileSet()
		for name, file := range parsePackage(t, fset, dir).Files {
			for _, d := range file.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.VAR {
					continue
				}
				for _, s := range g.Specs {
					for _, id := range s.(*ast.ValueSpec).Names {
						if id.IsExported() && !strings.HasPrefix(id.Name, "Err") {
							t.Errorf("%s exports the variable %s", name, id.Name)
						}
					}
				}
			}
		}
	}
}
