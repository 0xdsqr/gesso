package apidoc

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestExportedNamesHaveDocs fails for any exported package, type, function,
// method, constant, variable or struct field without a doc comment. Fields
// grouped on one line, or in a one-line struct, share their type's comment.
func TestExportedNamesHaveDocs(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	packages := map[string]bool{}
	documented := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "examples", "cmd", "internal", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		packages[dir] = true
		if f.Doc != nil {
			documented[dir] = true
		}
		for _, missing := range undocumented(fset, f) {
			t.Errorf("%s: %s has no doc comment", missing.pos, missing.name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) == 0 {
		t.Fatal("found no packages")
	}
	for dir := range packages {
		if !documented[dir] {
			t.Errorf("%s: package has no package comment", dir)
		}
	}
}

type miss struct {
	pos  token.Position
	name string
}

func undocumented(fset *token.FileSet, f *ast.File) []miss {
	var out []miss
	add := func(p token.Pos, name string) { out = append(out, miss{fset.Position(p), name}) }
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Doc == nil && d.Name.IsExported() && exportedRecv(d) {
				add(d.Pos(), d.Name.Name)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					if !s.Name.IsExported() {
						continue
					}
					hasDoc := s.Doc != nil || d.Doc != nil
					if !hasDoc {
						add(s.Pos(), s.Name.Name)
					}
					if it, ok := s.Type.(*ast.InterfaceType); ok {
						for _, m := range it.Methods.List {
							for _, n := range m.Names {
								if n.IsExported() && m.Doc == nil && m.Comment == nil {
									add(n.Pos(), s.Name.Name+"."+n.Name)
								}
							}
						}
						continue
					}
					st, ok := s.Type.(*ast.StructType)
					if !ok {
						continue
					}
					oneLine := fset.Position(st.Pos()).Line == fset.Position(st.End()).Line
					for _, fl := range st.Fields.List {
						if fl.Doc != nil || fl.Comment != nil || hasDoc && (oneLine || len(fl.Names) > 1) {
							continue
						}
						for _, n := range fl.Names {
							if n.IsExported() {
								add(n.Pos(), s.Name.Name+"."+n.Name)
							}
						}
					}
				case *ast.ValueSpec:
					if s.Doc != nil || s.Comment != nil || d.Doc != nil {
						continue
					}
					for _, n := range s.Names {
						if n.IsExported() {
							add(n.Pos(), n.Name)
						}
					}
				}
			}
		}
	}
	return out
}

func exportedRecv(d *ast.FuncDecl) bool {
	if d.Recv == nil {
		return true
	}
	t := d.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	if ix, ok := t.(*ast.IndexExpr); ok {
		t = ix.X
	}
	id, ok := t.(*ast.Ident)
	return !ok || id.IsExported()
}
