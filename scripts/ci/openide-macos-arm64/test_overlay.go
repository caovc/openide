// The Apple Silicon preview runs a named set of checks. Building all of the
// workbench's unrelated test fixtures at once can exhaust a hosted runner.
// Supply go test with an overlay that omits whole, unreferenced test files.
// The signed app, non-test code and the normal Go test suite are unaffected.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: test_overlay WORKBENCH_DIR TEST_NAME...")
		os.Exit(2)
	}
	omit, err := testOverlay(os.Args[1], os.Args[2:])
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(struct{ Replace map[string]string }{omit})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Omitted %d unrelated workbench test files from the preview build.\n", len(omit))
}

func testOverlay(dir string, names []string) (map[string]string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	files := make(map[string]*ast.File)
	owners := make(map[string][]string)
	types := make(map[string]bool)
	methods := make(map[string][]string)
	keep := map[string]bool{}
	work := []string{}
	include := func(path string) {
		if !keep[path] {
			keep[path] = true
			work = append(work, path)
		}
	}

	// Leave build constraints to Go. Index all platform variants, erring on
	// the side of including extra files when names overlap.
	fset := token.NewFileSet()
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files[path] = file
		declare := func(name string) {
			if name != "_" {
				owners[name] = append(owners[name], path)
			}
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil {
					// A test method can implement an interface without any
					// explicit reference to the method name. Keep it with
					// its receiver (including generic receiver types).
					typ := d.Recv.List[0].Type
					if ptr, ok := typ.(*ast.StarExpr); ok {
						typ = ptr.X
					}
					if id, ok := typ.(*ast.Ident); ok {
						declare(id.Name)
						methods[id.Name] = append(methods[id.Name], path)
					} else {
						include(path)
					}
					continue
				}
				declare(d.Name.Name)
				if d.Name.Name == "TestMain" || d.Name.Name == "init" {
					include(path)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.ImportSpec:
						if s.Name != nil && s.Name.Name == "_" {
							include(path)
						}
					case *ast.TypeSpec:
						types[s.Name.Name] = true
						declare(s.Name.Name)
					case *ast.ValueSpec:
						if d.Tok == token.VAR { // Preserve package initialization.
							include(path)
						}
						for _, name := range s.Names {
							declare(name.Name)
						}
					}
				}
			}
		}
	}

	// Methods on production types can affect interface assertions without
	// a test mentioning either the method or the type directly.
	for name, paths := range methods {
		if !types[name] {
			for _, path := range paths {
				include(path)
			}
		}
	}

	// The manifest also lists checks from datasession and pluginservice.
	// Their packages are compiled in full. The workflow still requires a
	// PASS for every name, independently of how Go selected the files.
	for _, name := range names {
		for _, path := range owners[name] {
			include(path)
		}
	}
	for len(work) > 0 {
		path := work[0]
		work = work[1:]
		ast.Inspect(files[path], func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				for _, dep := range owners[id.Name] {
					include(dep)
				}
			}
			return true
		})
	}
	omit := map[string]string{}
	for path := range files {
		if !keep[path] {
			omit[path] = ""
		}
	}
	return omit, nil
}
