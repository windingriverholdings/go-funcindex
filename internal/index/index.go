// Package index builds the function index: one row per function, method
// and type of a Go module, with whether a test ran it.
package index

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Header is the first line of the output.
var Header = []string{"id", "kind", "visibility", "signature", "tested", "callers", "file", "doc", "shape"}

const (
	absent      = "-"
	maxDocRunes = 160
)

// Options select which rows Build returns.
type Options struct {
	// All includes unexported (priv) rows. Without it they are omitted, so
	// the committed index never carries private names.
	All bool
	// Promotable keeps only tested int and priv functions whose signature
	// names no internal or unexported type. It implies All.
	Promotable bool
}

// Row is one index line.
type Row struct {
	ID, Kind, Visibility, Signature, Tested, Callers, File, Doc, Shape string
	promotable                                                         bool
}

// Fields returns the row's nine columns in output order.
func (r Row) Fields() []string {
	return []string{r.ID, r.Kind, r.Visibility, r.Signature, r.Tested, r.Callers, r.File, r.Doc, r.Shape}
}

// Build indexes the module in dir, using prof to decide which functions are
// tested. The rows come back sorted by id.
func Build(ctx context.Context, dir string, prof *Profile, opts Options) ([]Row, error) {
	m, err := load(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !profileCoversModule(m, prof) {
		return nil, fmt.Errorf("the coverage profile has no entry for any file of module %s, so every function would read tested: no; regenerate the profile from this module with go test -coverpkg=./... -coverprofile=cover.out ./...", m.path)
	}
	all := opts.All || opts.Promotable
	callers := countCallers(m)
	ifaces := moduleInterfaces(m, all)

	var rows []Row
	for _, p := range m.pkgs {
		if p.name == "main" {
			continue
		}
		for _, f := range p.files {
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if r, ok := funcRow(m, p, d, prof, callers); ok {
						rows = append(rows, r)
					}
				case *ast.GenDecl:
					rows = append(rows, typeRows(m, p, d, ifaces)...)
				}
			}
		}
	}

	var out []Row
	for _, r := range rows {
		if r.Visibility == "priv" && !all {
			continue
		}
		if opts.Promotable && !(r.Kind == "func" && r.promotable && r.Tested == "yes") {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		return out[i].Kind < out[j].Kind
	})
	return out, nil
}

// Write prints the header and rows, one tab-separated line each.
func Write(w io.Writer, rows []Row) error {
	if _, err := fmt.Fprintln(w, strings.Join(Header, "\t")); err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := fmt.Fprintln(w, strings.Join(r.Fields(), "\t")); err != nil {
			return err
		}
	}
	return nil
}

// coverKey is the name a coverage profile uses for a source file.
func coverKey(p *pkg, filename string) string {
	return p.path + "/" + filepath.Base(filename)
}

// profileCoversModule reports whether the profile names at least one file of
// the module. A profile from another module names none, and without this
// check it would mark every function untested and still exit 0.
func profileCoversModule(m *module, prof *Profile) bool {
	for _, p := range m.pkgs {
		for _, f := range p.files {
			if prof.hasFile(coverKey(p, m.fset.Position(f.Pos()).Filename)) {
				return true
			}
		}
	}
	return false
}

func funcRow(m *module, p *pkg, d *ast.FuncDecl, prof *Profile, callers map[string]map[string]struct{}) (Row, bool) {
	name := d.Name.Name
	recv := recvName(d)
	if name == "_" || (recv == "" && name == "init") {
		return Row{}, false
	}
	obj, ok := p.info.Defs[d.Name].(*types.Func)
	if !ok {
		return Row{}, false
	}
	sig := obj.Type().(*types.Signature)
	id := funcKey(p.path, recv, name)
	pos := m.fset.Position(d.Pos())
	end := m.fset.Position(d.End())
	tested := "no"
	if prof.Tested(coverKey(p, pos.Filename), pos.Line, end.Line) {
		tested = "yes"
	}
	vis := visibility(p.path, name, recv)
	return Row{
		ID:         id,
		Kind:       "func",
		Visibility: vis,
		Signature:  funcSignature(m.fset, d),
		Tested:     tested,
		Callers:    fmt.Sprint(len(callers[id])),
		File:       relFile(m, pos.Filename),
		Doc:        firstSentence(d.Doc),
		Shape:      shape(sig),
		promotable: vis != "pub" && !exposesPrivate(sig, map[types.Type]bool{}),
	}, true
}

func typeRows(m *module, p *pkg, d *ast.GenDecl, ifaces []moduleIface) []Row {
	if d.Tok != token.TYPE {
		return nil
	}
	var rows []Row
	for _, spec := range d.Specs {
		ts := spec.(*ast.TypeSpec)
		if ts.Name.Name == "_" {
			continue
		}
		docGroup := ts.Doc
		if docGroup == nil && len(d.Specs) == 1 {
			docGroup = d.Doc
		}
		obj, _ := p.info.Defs[ts.Name].(*types.TypeName)
		sig := absent
		if obj != nil {
			sig = implementsColumn(obj, ifaces)
		}
		rows = append(rows, Row{
			ID:         funcKey(p.path, "", ts.Name.Name),
			Kind:       "type",
			Visibility: visibility(p.path, ts.Name.Name, ""),
			Signature:  sig,
			Tested:     absent,
			Callers:    absent,
			File:       relFile(m, m.fset.Position(ts.Pos()).Filename),
			Doc:        firstSentence(docGroup),
			Shape:      absent,
		})
	}
	return rows
}

// moduleIface is a named, non-empty interface declared in the module and
// visible under the active visibility filter.
type moduleIface struct {
	id    string
	iface *types.Interface
}

// moduleInterfaces lists the interfaces a type row may name. Honouring the
// visibility filter keeps a private interface name out of the default
// output, which is the file that gets committed.
func moduleInterfaces(m *module, all bool) []moduleIface {
	var out []moduleIface
	for _, p := range m.pkgs {
		if p.name == "main" {
			continue
		}
		scope := p.types.Scope()
		for _, name := range scope.Names() {
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			named, ok := tn.Type().(*types.Named)
			if !ok || named.TypeParams().Len() > 0 {
				continue
			}
			it, ok := named.Underlying().(*types.Interface)
			if !ok || it.NumMethods() == 0 {
				continue
			}
			if !all && visibility(p.path, name, "") == "priv" {
				continue
			}
			out = append(out, moduleIface{id: funcKey(p.path, "", name), iface: it})
		}
	}
	return out
}

func implementsColumn(obj *types.TypeName, ifaces []moduleIface) string {
	named, ok := obj.Type().(*types.Named)
	if !ok || named.TypeParams().Len() > 0 {
		return absent
	}
	if _, isIface := named.Underlying().(*types.Interface); isIface {
		return absent
	}
	var ids []string
	for _, mi := range ifaces {
		if types.Implements(named, mi.iface) || types.Implements(types.NewPointer(named), mi.iface) {
			ids = append(ids, mi.id)
		}
	}
	if len(ids) == 0 {
		return absent
	}
	sort.Strings(ids)
	return "implements " + strings.Join(ids, ", ")
}

// countCallers maps a function id to the distinct module functions whose
// non-test body names it. Calls through an interface are not counted: the
// checker resolves them to the interface method, not to an implementation.
func countCallers(m *module) map[string]map[string]struct{} {
	out := map[string]map[string]struct{}{}
	for _, p := range m.pkgs {
		for _, f := range p.files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				caller := funcKey(p.path, recvName(fd), fd.Name.Name)
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					id, ok := n.(*ast.Ident)
					if !ok {
						return true
					}
					fn, ok := p.info.Uses[id].(*types.Func)
					if !ok || fn.Pkg() == nil {
						return true
					}
					fn = fn.Origin()
					callee := funcKey(fn.Pkg().Path(), recvOf(fn), fn.Name())
					if callee == caller {
						return true
					}
					if out[callee] == nil {
						out[callee] = map[string]struct{}{}
					}
					out[callee][caller] = struct{}{}
					return true
				})
			}
		}
	}
	return out
}

func funcKey(pkgPath, recv, name string) string {
	if recv != "" {
		return pkgPath + "." + recv + "." + name
	}
	return pkgPath + "." + name
}

// recvName returns the receiver's type name without pointer or type
// parameters, or "" for a plain function.
func recvName(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return ""
	}
	e := d.Recv.List[0].Type
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

func recvOf(fn *types.Func) string {
	r := fn.Signature().Recv()
	if r == nil {
		return ""
	}
	t := r.Type()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}

// visibility is pub (importable by other modules), int (exported but under
// an internal path) or priv (unexported name, or method of an unexported type).
func visibility(pkgPath, name, recv string) string {
	if !ast.IsExported(name) || (recv != "" && !ast.IsExported(recv)) {
		return "priv"
	}
	if isInternalPath(pkgPath) {
		return "int"
	}
	return "pub"
}

func isInternalPath(path string) bool {
	for _, el := range strings.Split(path, "/") {
		if el == "internal" {
			return true
		}
	}
	return false
}

func relFile(m *module, filename string) string {
	rel, err := filepath.Rel(m.dir, filename)
	if err != nil {
		return filepath.ToSlash(filename)
	}
	return filepath.ToSlash(rel)
}

// funcSignature prints the parameters and results as written in source,
// on one line, without the "func" keyword or the name.
func funcSignature(fset *token.FileSet, d *ast.FuncDecl) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, d.Type); err != nil {
		return absent
	}
	return oneLine(strings.TrimPrefix(buf.String(), "func"))
}

// firstSentence returns the first sentence of a doc comment, cut at
// maxDocRunes, or "-" when there is none.
func firstSentence(g *ast.CommentGroup) string {
	if g == nil {
		return absent
	}
	text := oneLine(g.Text())
	for i := 0; i < len(text); i++ {
		if text[i] == '.' && (i+1 == len(text) || text[i+1] == ' ') {
			text = text[:i+1]
			break
		}
	}
	if utf8.RuneCountInString(text) > maxDocRunes {
		text = string([]rune(text)[:maxDocRunes])
	}
	if text == "" {
		return absent
	}
	return text
}

func oneLine(s string) string {
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

// shape lists parameter and result types with package names removed, for
// matching functions that differ only in names.
func shape(sig *types.Signature) string {
	return "(" + typeList(sig.Params(), sig.Variadic()) + ")(" + typeList(sig.Results(), false) + ")"
}

func typeList(t *types.Tuple, variadic bool) string {
	parts := make([]string, t.Len())
	for i := range parts {
		ty := t.At(i).Type()
		if variadic && i == t.Len()-1 {
			if s, ok := ty.(*types.Slice); ok {
				parts[i] = "..." + bare(s.Elem())
				continue
			}
		}
		parts[i] = bare(ty)
	}
	return strings.Join(parts, ",")
}

func bare(t types.Type) string {
	return types.TypeString(t, func(*types.Package) string { return "" })
}

// exposesPrivate reports whether t names, anywhere inside it, an
// unexported type or a type declared under an internal path. Such a
// function cannot move to an importable package without dragging that
// type along. Universe types (int, error) and exported types of any other
// package pass.
func exposesPrivate(t types.Type, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	switch t := t.(type) {
	case *types.Named:
		if badTypeName(t.Obj()) {
			return true
		}
		for i := range t.TypeArgs().Len() {
			if exposesPrivate(t.TypeArgs().At(i), seen) {
				return true
			}
		}
	case *types.Alias:
		return badTypeName(t.Obj()) || exposesPrivate(types.Unalias(t), seen)
	case *types.Pointer:
		return exposesPrivate(t.Elem(), seen)
	case *types.Slice:
		return exposesPrivate(t.Elem(), seen)
	case *types.Array:
		return exposesPrivate(t.Elem(), seen)
	case *types.Chan:
		return exposesPrivate(t.Elem(), seen)
	case *types.Map:
		return exposesPrivate(t.Key(), seen) || exposesPrivate(t.Elem(), seen)
	case *types.Signature:
		if t.Recv() != nil && exposesPrivate(t.Recv().Type(), seen) {
			return true
		}
		return exposesPrivateTuple(t.Params(), seen) || exposesPrivateTuple(t.Results(), seen)
	case *types.Struct:
		for i := range t.NumFields() {
			if exposesPrivate(t.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.Interface:
		for i := range t.NumExplicitMethods() {
			if exposesPrivate(t.ExplicitMethod(i).Type(), seen) {
				return true
			}
		}
		for i := range t.NumEmbeddeds() {
			if exposesPrivate(t.EmbeddedType(i), seen) {
				return true
			}
		}
	case *types.TypeParam:
		return exposesPrivate(t.Constraint(), seen)
	case *types.Union:
		for i := range t.Len() {
			if exposesPrivate(t.Term(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

func exposesPrivateTuple(t *types.Tuple, seen map[types.Type]bool) bool {
	for i := range t.Len() {
		if exposesPrivate(t.At(i).Type(), seen) {
			return true
		}
	}
	return false
}

func badTypeName(obj *types.TypeName) bool {
	if obj.Pkg() == nil {
		return false
	}
	return !obj.Exported() || isInternalPath(obj.Pkg().Path())
}
