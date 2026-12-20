package index

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// listPackage is the part of "go list -json" output the generator reads.
type listPackage struct {
	ImportPath string
	Name       string
	Dir        string
	GoFiles    []string
	Export     string
	Standard   bool
	DepOnly    bool
	ImportMap  map[string]string
	Module     *struct {
		Main bool
		Path string
		Dir  string
	}
	Error *struct{ Err string }
}

// pkg is one module package parsed and type-checked from source.
type pkg struct {
	path, name string
	files      []*ast.File
	types      *types.Package
	info       *types.Info
}

// module is every non-test package of the module in dir.
type module struct {
	path string
	dir  string
	fset *token.FileSet
	pkgs []*pkg
}

// load runs go list to find the module's packages and the compiled export
// data of their dependencies, then type-checks each module package from
// source. go list prints dependencies before dependents, so a module
// package is always checked after the module packages it imports, and the
// checker then sees one set of type objects for the whole module. Without
// that, an interface in one package would never match a method signature
// written in another.
func load(ctx context.Context, dir string) (*module, error) {
	listed, err := goList(ctx, dir)
	if err != nil {
		return nil, err
	}
	exports := map[string]string{}
	for _, lp := range listed {
		if lp.Export != "" {
			exports[lp.ImportPath] = lp.Export
		}
		for from, to := range lp.ImportMap {
			if _, ok := exports[from]; !ok {
				exports[from] = exports[to]
			}
		}
	}

	m := &module{fset: token.NewFileSet()}
	imp := &moduleImporter{source: map[string]*types.Package{}}
	imp.gc = importer.ForCompiler(m.fset, "gc", func(path string) (io.ReadCloser, error) {
		file := exports[path]
		if file == "" {
			return nil, fmt.Errorf("go list gave no compiled export data for %q", path)
		}
		return os.Open(file)
	})

	for _, lp := range listed {
		if lp.DepOnly || lp.Standard || lp.Module == nil || !lp.Module.Main || len(lp.GoFiles) == 0 {
			continue
		}
		if m.dir == "" {
			m.dir, m.path = lp.Module.Dir, lp.Module.Path
		}
		p, err := checkPackage(m.fset, lp, imp)
		if err != nil {
			return nil, err
		}
		imp.source[lp.ImportPath] = p.types
		m.pkgs = append(m.pkgs, p)
	}
	if len(m.pkgs) == 0 {
		return nil, fmt.Errorf("go list found no packages in %s; run funcindex from a Go module directory or pass one", dir)
	}
	return m, nil
}

func goList(ctx context.Context, dir string) ([]listPackage, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-e", "-export", "-deps",
		"-json=ImportPath,Name,Dir,GoFiles,Export,Standard,DepOnly,ImportMap,Module,Error", "./...")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list in %s failed: %w: %s", dir, err, strings.TrimSpace(stderr.String()))
	}
	var out []listPackage
	dec := json.NewDecoder(&stdout)
	for {
		var lp listPackage
		if err := dec.Decode(&lp); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("reading go list output: %w", err)
		}
		if lp.Error != nil && !lp.DepOnly {
			return nil, fmt.Errorf("go list reports a problem with %s: %s", lp.ImportPath, lp.Error.Err)
		}
		out = append(out, lp)
	}
	return out, nil
}

func checkPackage(fset *token.FileSet, lp listPackage, imp types.Importer) (*pkg, error) {
	p := &pkg{path: lp.ImportPath, name: lp.Name}
	for _, name := range lp.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(lp.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", name, err)
		}
		p.files = append(p.files, f)
	}
	p.info = &types.Info{
		Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{},
	}
	var first error
	conf := types.Config{Importer: imp, Error: func(err error) {
		if first == nil {
			first = err
		}
	}}
	tp, _ := conf.Check(lp.ImportPath, fset, p.files, p.info)
	if first != nil {
		return nil, fmt.Errorf("type-checking %s: %w", lp.ImportPath, first)
	}
	p.types = tp
	return p, nil
}

// moduleImporter hands out the source-checked package for a module path
// and the compiled export data for everything else.
type moduleImporter struct {
	source map[string]*types.Package
	gc     types.Importer
}

func (m *moduleImporter) Import(path string) (*types.Package, error) {
	if p, ok := m.source[path]; ok {
		return p, nil
	}
	return m.gc.Import(path)
}
