package edit_test

import (
	"bytes"
	"flag"
	"go/ast"
	"go/doc"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// surface prints the exported declarations of the package in dir, without
// doc comments or bodies, so a change to the public API shows up in review.
func surface(t *testing.T, dir string) string {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, pkg := range pkgs {
		p := doc.New(pkg, "./", 0)
		show := func(node ast.Node) {
			switch d := node.(type) {
			case *ast.GenDecl:
				d.Doc = nil
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						s.Doc, s.Comment = nil, nil
						if st, ok := s.Type.(*ast.StructType); ok {
							for _, f := range st.Fields.List {
								f.Doc, f.Comment = nil, nil
							}
						}
					case *ast.ValueSpec:
						s.Doc, s.Comment = nil, nil
					}
				}
			case *ast.FuncDecl:
				d.Doc, d.Body = nil, nil
			}
			if err := format.Node(&out, fset, node); err != nil {
				t.Fatal(err)
			}
			out.WriteString("\n\n")
		}
		for _, v := range p.Consts {
			show(v.Decl)
		}
		for _, v := range p.Vars {
			show(v.Decl)
		}
		for _, f := range p.Funcs {
			show(f.Decl)
		}
		for _, ty := range p.Types {
			show(ty.Decl)
			for _, v := range ty.Consts {
				show(v.Decl)
			}
			for _, f := range ty.Funcs {
				show(f.Decl)
			}
			for _, m := range ty.Methods {
				show(m.Decl)
			}
		}
	}
	return out.String()
}

func TestPublicSurface(t *testing.T) {
	for _, pkg := range []struct{ dir, golden string }{
		{".", "testdata/api.golden"},
		{"tea", "tea/testdata/api.golden"},
	} {
		t.Run(pkg.dir, func(t *testing.T) {
			got := surface(t, pkg.dir)
			if *update {
				os.MkdirAll(filepath.Dir(pkg.golden), 0o755)
				if err := os.WriteFile(pkg.golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(pkg.golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("the public API changed; run go test ./edit -run TestPublicSurface -update and review the diff\n--- got\n%s", got)
			}
		})
	}
}
