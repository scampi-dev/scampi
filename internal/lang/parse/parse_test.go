// SPDX-License-Identifier: GPL-3.0-only

package parse

import (
	"strings"
	"testing"

	"scampi.dev/scampi/internal/lang/ast"
	"scampi.dev/scampi/internal/lang/lex"
)

// parseFile is a test helper that parses src and fails the test on
// any lexer or parser error.
func parseFile(t *testing.T, src string) *ast.File {
	t.Helper()
	l := lex.New("test.scampi", []byte(src))
	p := New(l)
	f := p.Parse()
	if errs := l.Errors(); len(errs) > 0 {
		t.Fatalf("lexer errors: %v", errs)
	}
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parser errors: %v", errs)
	}
	return f
}

// parseExprOnly parses src as a single expression (wraps it in a
// let-binding to make the grammar happy, then extracts the value).
func parseExprOnly(t *testing.T, src string) ast.Expr {
	t.Helper()
	f := parseFile(t, "module main\nlet x = "+src)
	if len(f.Decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(f.Decls))
	}
	let, ok := f.Decls[0].(*ast.LetDecl)
	if !ok {
		t.Fatalf("expected LetDecl, got %T", f.Decls[0])
	}
	return let.Value
}

// imports
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsSingleImport(t *testing.T) {
	f := parseFile(t, `
module main
import "std"
`)
	if len(f.Imports) != 1 {
		t.Fatalf("expected 1 import, got %d", len(f.Imports))
	}
	if f.Imports[0].Path != "std" {
		t.Errorf("import path: got %q, want %q", f.Imports[0].Path, "std")
	}
}

func Test_Parse_PreservesImportOrder(t *testing.T) {
	f := parseFile(t, `
module main
import "std"
import "std/rest"
import "github.com/scampi-dev/modules/unifi"
`)
	if len(f.Imports) != 3 {
		t.Fatalf("expected 3 imports, got %d", len(f.Imports))
	}
	wants := []string{"std", "std/rest", "github.com/scampi-dev/modules/unifi"}
	for i, want := range wants {
		if f.Imports[i].Path != want {
			t.Errorf("import %d: got %q, want %q", i, f.Imports[i].Path, want)
		}
	}
}

// type decl
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsTypeDecl(t *testing.T) {
	f := parseFile(t, `
module main
type User {
    name: string
    groups: list[string] = []
    shell: string = "/bin/bash"
}
`)
	if len(f.Decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(f.Decls))
	}
	s, ok := f.Decls[0].(*ast.TypeDecl)
	if !ok {
		t.Fatalf("expected TypeDecl, got %T", f.Decls[0])
	}
	if s.Name.Name != "User" {
		t.Errorf("type name: got %q, want %q", s.Name.Name, "User")
	}
	if len(s.Fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(s.Fields))
	}
	if s.Fields[0].Name.Name != "name" {
		t.Errorf("field 0 name: got %q, want %q", s.Fields[0].Name.Name, "name")
	}
	if s.Fields[1].Default == nil {
		t.Error("field 1 should have default")
	}
}

func Test_Parse_ReturnsInlineBlockExpr(t *testing.T) {
	f := parseFile(t, `
module main
func f() int { return 1 }
f() { let x = 1 }
`)
	if len(f.Stmts) != 1 {
		t.Fatalf("expected 1 stmt, got %d", len(f.Stmts))
	}
	es, ok := f.Stmts[0].(*ast.ExprStmt)
	if !ok {
		t.Fatalf("expected ExprStmt, got %T", f.Stmts[0])
	}
	_, ok = es.Expr.(*ast.BlockExpr)
	if !ok {
		t.Fatalf("expected BlockExpr, got %T", es.Expr)
	}
}

func Test_Parse_ReturnsNilFieldsForOpaqueType(t *testing.T) {
	f := parseFile(t, `
module main
type Step
type Target
`)
	if len(f.Decls) != 2 {
		t.Fatalf("expected 2 decls, got %d", len(f.Decls))
	}
	s := f.Decls[0].(*ast.TypeDecl)
	if s.Name.Name != "Step" {
		t.Errorf("type name: got %q, want %q", s.Name.Name, "Step")
	}
	if s.Fields != nil {
		t.Error("opaque type should have nil fields")
	}
}

// enum decl
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsEnumDecl(t *testing.T) {
	f := parseFile(t, `
module main
enum PkgState { present, absent, latest }
`)
	e := f.Decls[0].(*ast.EnumDecl)
	if e.Name.Name != "PkgState" {
		t.Errorf("enum name: got %q", e.Name.Name)
	}
	if len(e.Variants) != 3 {
		t.Fatalf("expected 3 variants, got %d", len(e.Variants))
	}
	wants := []string{"present", "absent", "latest"}
	for i, w := range wants {
		if e.Variants[i].Name != w {
			t.Errorf("variant %d: got %q, want %q", i, e.Variants[i].Name, w)
		}
	}
}

// func decl
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsFuncDecl(t *testing.T) {
	f := parseFile(t, `
module main
func build_url(host: string, path: string = "/") string {
    return "done"
}
`)
	fn := f.Decls[0].(*ast.FuncDecl)
	if fn.Name.Name != "build_url" {
		t.Errorf("func name: got %q", fn.Name.Name)
	}
	if len(fn.Params) != 2 {
		t.Fatalf("expected 2 params, got %d", len(fn.Params))
	}
	if fn.Params[0].Name.Name != "host" {
		t.Errorf("param 0 name: %q", fn.Params[0].Name.Name)
	}
	if fn.Params[1].Default == nil {
		t.Error("param 1 should have default")
	}
	if fn.Ret == nil {
		t.Error("func should have return type")
	}
	if fn.Body == nil || len(fn.Body.Stmts) == 0 {
		t.Fatal("func body empty")
	}
	if _, ok := fn.Body.Stmts[0].(*ast.ReturnStmt); !ok {
		t.Errorf("expected ReturnStmt, got %T", fn.Body.Stmts[0])
	}
}

// decl decl
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsDeclWithBody(t *testing.T) {
	f := parseFile(t, `
module main
decl create_user(name: string, shell: string = "/bin/bash") Step {
    std.user { name = self.name, shell = self.shell }
}
`)
	s := f.Decls[0].(*ast.DeclDecl)
	if len(s.Name.Parts) != 1 || s.Name.Parts[0].Name != "create_user" {
		t.Errorf("decl name wrong")
	}
	if len(s.Params) != 2 {
		t.Fatalf("expected 2 params, got %d", len(s.Params))
	}
	if s.Body == nil || len(s.Body.Stmts) != 1 {
		t.Fatalf("expected 1 body stmt, got %v", s.Body)
	}
}

func Test_Parse_OmitsBodyForDeclStub(t *testing.T) {
	f := parseFile(t, `
module main
decl pkg(packages: list[string], state: PkgState = PkgState.present) Step
`)
	s := f.Decls[0].(*ast.DeclDecl)
	if s.Body != nil {
		t.Error("stub should have no body")
	}
	if s.Ret == nil {
		t.Error("stub should have return type")
	}
}

func Test_Parse_PreservesDottedDeclName(t *testing.T) {
	f := parseFile(t, `
module main
decl container.instance(name: string) Step
`)
	s := f.Decls[0].(*ast.DeclDecl)
	if len(s.Name.Parts) != 2 {
		t.Fatalf("expected dotted name with 2 parts, got %d", len(s.Name.Parts))
	}
	if s.Name.Parts[0].Name != "container" || s.Name.Parts[1].Name != "instance" {
		t.Errorf("dotted name parts wrong: %v", s.Name.Parts)
	}
}

// let
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsLetDecl(t *testing.T) {
	f := parseFile(t, `
module main
let version = "1.2.3"
`)
	d := f.Decls[0].(*ast.LetDecl)
	if d.Name.Name != "version" {
		t.Errorf("let name: %q", d.Name.Name)
	}
	if _, ok := d.Value.(*ast.StringLit); !ok {
		t.Errorf("expected StringLit value, got %T", d.Value)
	}
}

func Test_Parse_PreservesLetTypeAnnotation(t *testing.T) {
	f := parseFile(t, `
module main
let n: int = 42
`)
	d := f.Decls[0].(*ast.LetDecl)
	if d.Type == nil {
		t.Error("let should have type annotation")
	}
}

// expressions
// -----------------------------------------------------------------------------

func Test_Parse_OrdersArithmeticByPrecedence(t *testing.T) {
	e := parseExprOnly(t, "1 + 2 * 3")
	bin, ok := e.(*ast.BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr at top, got %T", e)
	}
	// Precedence: 1 + (2 * 3)
	if _, ok := bin.Right.(*ast.BinaryExpr); !ok {
		t.Errorf("expected nested BinaryExpr on right, got %T", bin.Right)
	}
}

func Test_Parse_BindsComparisonTighterThanAnd(t *testing.T) {
	e := parseExprOnly(t, "a < b && c == d")
	bin := e.(*ast.BinaryExpr)
	// `&&` is lower precedence than `<` and `==`, so top is &&
	// with left = (a<b), right = (c==d)
	if _, ok := bin.Left.(*ast.BinaryExpr); !ok {
		t.Errorf("expected && left to be BinaryExpr, got %T", bin.Left)
	}
}

func Test_Parse_ReturnsSelectorExpr(t *testing.T) {
	e := parseExprOnly(t, "std.pkg.present")
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		t.Fatalf("expected SelectorExpr, got %T", e)
	}
	if sel.Sel.Name != "present" {
		t.Errorf("outer selector: %q", sel.Sel.Name)
	}
}

func Test_Parse_ReturnsCallExprWithArgs(t *testing.T) {
	e := parseExprOnly(t, `std.env("HOME", "/root")`)
	call, ok := e.(*ast.CallExpr)
	if !ok {
		t.Fatalf("expected CallExpr, got %T", e)
	}
	if len(call.Args) != 2 {
		t.Errorf("expected 2 args, got %d", len(call.Args))
	}
}

func Test_Parse_ReturnsIndexExpr(t *testing.T) {
	e := parseExprOnly(t, `xs[0]`)
	idx, ok := e.(*ast.IndexExpr)
	if !ok {
		t.Fatalf("expected IndexExpr, got %T", e)
	}
	_ = idx
}

func Test_Parse_ReturnsListLit(t *testing.T) {
	e := parseExprOnly(t, `[1, 2, 3]`)
	l, ok := e.(*ast.ListLit)
	if !ok {
		t.Fatalf("expected ListLit, got %T", e)
	}
	if len(l.Items) != 3 {
		t.Errorf("expected 3 items, got %d", len(l.Items))
	}
}

func Test_Parse_ReturnsEmptyListLit(t *testing.T) {
	e := parseExprOnly(t, `[]`)
	l := e.(*ast.ListLit)
	if len(l.Items) != 0 {
		t.Errorf("expected empty list, got %d items", len(l.Items))
	}
}

func Test_Parse_ReturnsMapLit(t *testing.T) {
	e := parseExprOnly(t, `{"a": 1, "b": 2}`)
	m, ok := e.(*ast.MapLit)
	if !ok {
		t.Fatalf("expected MapLit, got %T", e)
	}
	if len(m.Entries) != 2 {
		t.Errorf("expected 2 entries, got %d", len(m.Entries))
	}
}

func Test_Parse_ReturnsTypedStructLit(t *testing.T) {
	e := parseExprOnly(t, `User { name = "alice", age = 30 }`)
	s, ok := e.(*ast.StructLit)
	if !ok {
		t.Fatalf("expected StructLit, got %T", e)
	}
	if len(s.Fields) != 2 {
		t.Errorf("expected 2 fields, got %d", len(s.Fields))
	}
	if s.Type == nil {
		t.Error("struct lit should have type")
	}
}

func Test_Parse_OmitsTypeOnInferredStructLit(t *testing.T) {
	e := parseExprOnly(t, `{ name = "alice" }`)
	s, ok := e.(*ast.StructLit)
	if !ok {
		t.Fatalf("expected StructLit, got %T", e)
	}
	if s.Type != nil {
		t.Error("inferred struct lit should have no type")
	}
}

func Test_Parse_ReturnsIfExpr(t *testing.T) {
	e := parseExprOnly(t, `if x { 1 } else { 2 }`)
	ife, ok := e.(*ast.IfExpr)
	if !ok {
		t.Fatalf("expected IfExpr, got %T", e)
	}
	_ = ife
}

func Test_Parse_ReturnsListCompWithCond(t *testing.T) {
	e := parseExprOnly(t, `[x * 2 for x in xs if x > 0]`)
	c, ok := e.(*ast.ListComp)
	if !ok {
		t.Fatalf("expected ListComp, got %T", e)
	}
	if c.Cond == nil {
		t.Error("list comp should have condition")
	}
}

// statements
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsForStmt(t *testing.T) {
	f := parseFile(t, `
module main
func f() list[int] {
    for x in xs {
        x + 1
    }
    return []
}
`)
	fn := f.Decls[0].(*ast.FuncDecl)
	if _, ok := fn.Body.Stmts[0].(*ast.ForStmt); !ok {
		t.Errorf("expected ForStmt, got %T", fn.Body.Stmts[0])
	}
}

func Test_Parse_ReturnsIfStmtWithElse(t *testing.T) {
	f := parseFile(t, `
module main
func f() int {
    if x > 0 {
        return 1
    } else {
        return 2
    }
}
`)
	fn := f.Decls[0].(*ast.FuncDecl)
	ifs, ok := fn.Body.Stmts[0].(*ast.IfStmt)
	if !ok {
		t.Fatalf("expected IfStmt, got %T", fn.Body.Stmts[0])
	}
	if ifs.Else == nil {
		t.Error("if stmt should have else")
	}
}

// optional types
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsOptionalType(t *testing.T) {
	f := parseFile(t, `
module main
type X { name: string? }
`)
	s := f.Decls[0].(*ast.TypeDecl)
	if _, ok := s.Fields[0].Type.(*ast.OptionalType); !ok {
		t.Errorf("expected OptionalType, got %T", s.Fields[0].Type)
	}
}

func Test_Parse_ReturnsGenericType(t *testing.T) {
	f := parseFile(t, `
module main
type X { xs: list[string] }
`)
	s := f.Decls[0].(*ast.TypeDecl)
	if _, ok := s.Fields[0].Type.(*ast.GenericType); !ok {
		t.Errorf("expected GenericType, got %T", s.Fields[0].Type)
	}
}

func Test_Parse_ReturnsGenericMapType(t *testing.T) {
	f := parseFile(t, `
module main
type X { m: map[string, int] }
`)
	s := f.Decls[0].(*ast.TypeDecl)
	gt, ok := s.Fields[0].Type.(*ast.GenericType)
	if !ok {
		t.Fatalf("expected GenericType, got %T", s.Fields[0].Type)
	}
	if len(gt.Args) != 2 {
		t.Errorf("expected 2 generic args, got %d", len(gt.Args))
	}
}

// attributes
// -----------------------------------------------------------------------------

func Test_Parse_ReturnsMarkerAttribute(t *testing.T) {
	f := parseFile(t, `
module main
type User {
    @nonempty
    name: string
}
`)
	td := f.Decls[0].(*ast.TypeDecl)
	field := td.Fields[0]
	if len(field.Attributes) != 1 {
		t.Fatalf("expected 1 attribute, got %d", len(field.Attributes))
	}
	a := field.Attributes[0]
	if a.Name.Parts[0].Name != "nonempty" {
		t.Errorf("attr name: got %q, want %q", a.Name.Parts[0].Name, "nonempty")
	}
	if len(a.Positionals) != 0 || len(a.Named) != 0 {
		t.Errorf("marker attr should have no args, got %d positional, %d named",
			len(a.Positionals), len(a.Named))
	}
}

func Test_Parse_ReturnsSinglePositionalAttributeArg(t *testing.T) {
	f := parseFile(t, `
module main
type X {
    @since("0.5")
    v: string
}
`)
	field := f.Decls[0].(*ast.TypeDecl).Fields[0]
	if len(field.Attributes) != 1 {
		t.Fatalf("expected 1 attribute, got %d", len(field.Attributes))
	}
	a := field.Attributes[0]
	if a.Name.Parts[0].Name != "since" {
		t.Errorf("attr name: got %q, want %q", a.Name.Parts[0].Name, "since")
	}
	if len(a.Positionals) != 1 {
		t.Fatalf("expected 1 positional, got %d", len(a.Positionals))
	}
	if len(a.Named) != 0 {
		t.Errorf("expected 0 named, got %d", len(a.Named))
	}
}

func Test_Parse_ReturnsNamedAttributeArgs(t *testing.T) {
	f := parseFile(t, `
module main
type X {
    @path(absolute=true, on=remote)
    p: string
}
`)
	field := f.Decls[0].(*ast.TypeDecl).Fields[0]
	a := field.Attributes[0]
	if len(a.Positionals) != 0 {
		t.Errorf("expected 0 positionals, got %d", len(a.Positionals))
	}
	if len(a.Named) != 2 {
		t.Fatalf("expected 2 named, got %d", len(a.Named))
	}
	if a.Named[0].Name.Name != "absolute" {
		t.Errorf("named[0]: got %q, want %q", a.Named[0].Name.Name, "absolute")
	}
	if a.Named[1].Name.Name != "on" {
		t.Errorf("named[1]: got %q, want %q", a.Named[1].Name.Name, "on")
	}
}

func Test_Parse_SeparatesPositionalAndNamedAttributeArgs(t *testing.T) {
	f := parseFile(t, `
module main
type X {
    @x("foo", b=42)
    v: string
}
`)
	a := f.Decls[0].(*ast.TypeDecl).Fields[0].Attributes[0]
	if len(a.Positionals) != 1 {
		t.Fatalf("expected 1 positional, got %d", len(a.Positionals))
	}
	if len(a.Named) != 1 {
		t.Fatalf("expected 1 named, got %d", len(a.Named))
	}
}

func Test_Parse_ReturnsVariadicAttributePositionals(t *testing.T) {
	f := parseFile(t, `
module main
type X {
    @oneof("present", "absent", "latest")
    state: string
}
`)
	a := f.Decls[0].(*ast.TypeDecl).Fields[0].Attributes[0]
	if len(a.Positionals) != 3 {
		t.Fatalf("expected 3 positionals, got %d", len(a.Positionals))
	}
}

func Test_Parse_PreservesStackedAttributeOrder(t *testing.T) {
	f := parseFile(t, `
module main
type X {
    @nonempty
    @path(absolute=true)
    @oneof("a", "b")
    v: string
}
`)
	field := f.Decls[0].(*ast.TypeDecl).Fields[0]
	if len(field.Attributes) != 3 {
		t.Fatalf("expected 3 attributes, got %d", len(field.Attributes))
	}
	want := []string{"nonempty", "path", "oneof"}
	for i, w := range want {
		if field.Attributes[i].Name.Parts[0].Name != w {
			t.Errorf("attr[%d]: got %q, want %q",
				i, field.Attributes[i].Name.Parts[0].Name, w)
		}
	}
}

func Test_Parse_BindsAttributeToFuncParam(t *testing.T) {
	f := parseFile(t, `
module main
func secret(@secretkey name: string) string
`)
	fn := f.Decls[0].(*ast.FuncDecl)
	if len(fn.Params) != 1 {
		t.Fatalf("expected 1 param, got %d", len(fn.Params))
	}
	param := fn.Params[0]
	if len(param.Attributes) != 1 {
		t.Fatalf("expected 1 attribute, got %d", len(param.Attributes))
	}
	if param.Attributes[0].Name.Parts[0].Name != "secretkey" {
		t.Errorf("attr name: got %q, want %q",
			param.Attributes[0].Name.Parts[0].Name, "secretkey")
	}
}

func Test_Parse_BindsInlineAttributeToField(t *testing.T) {
	// Single attribute can be inline before the field name on the
	// same line. Useful for short markers like @nonempty.
	f := parseFile(t, `
module main
type X {
    @nonempty v: string
}
`)
	field := f.Decls[0].(*ast.TypeDecl).Fields[0]
	if len(field.Attributes) != 1 {
		t.Fatalf("expected 1 attribute, got %d", len(field.Attributes))
	}
	if field.Name.Name != "v" {
		t.Errorf("field name: got %q, want %q", field.Name.Name, "v")
	}
}

func Test_Parse_BindsAttributesToDeclParam(t *testing.T) {
	f := parseFile(t, `
module main
decl posix.copy(
    src: string,

    @path(absolute=true, on=remote)
    @nonempty
    dest: string,
)
`)
	d := f.Decls[0].(*ast.DeclDecl)
	if len(d.Params) != 2 {
		t.Fatalf("expected 2 params, got %d", len(d.Params))
	}
	if len(d.Params[0].Attributes) != 0 {
		t.Errorf("first param should have 0 attrs, got %d", len(d.Params[0].Attributes))
	}
	if len(d.Params[1].Attributes) != 2 {
		t.Fatalf("second param should have 2 attrs, got %d", len(d.Params[1].Attributes))
	}
	if d.Params[1].Attributes[0].Name.Parts[0].Name != "path" {
		t.Errorf("attr[0]: got %q", d.Params[1].Attributes[0].Name.Parts[0].Name)
	}
	if d.Params[1].Attributes[1].Name.Parts[0].Name != "nonempty" {
		t.Errorf("attr[1]: got %q", d.Params[1].Attributes[1].Name.Parts[0].Name)
	}
}

func Test_Parse_PreservesDottedAttributeName(t *testing.T) {
	f := parseFile(t, `
module main
type X {
    @std.nonempty
    v: string
}
`)
	a := f.Decls[0].(*ast.TypeDecl).Fields[0].Attributes[0]
	if len(a.Name.Parts) != 2 {
		t.Fatalf("expected dotted name with 2 parts, got %d", len(a.Name.Parts))
	}
	if a.Name.Parts[0].Name != "std" || a.Name.Parts[1].Name != "nonempty" {
		t.Errorf("dotted name parts: got [%s, %s], want [std, nonempty]",
			a.Name.Parts[0].Name, a.Name.Parts[1].Name)
	}
}

func Test_Parse_ReturnsMarkerAttrTypeDecl(t *testing.T) {
	f := parseFile(t, `
module main
type @nonempty {}
`)
	if len(f.Decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(f.Decls))
	}
	atd, ok := f.Decls[0].(*ast.AttrTypeDecl)
	if !ok {
		t.Fatalf("expected AttrTypeDecl, got %T", f.Decls[0])
	}
	if atd.Name.Name != "nonempty" {
		t.Errorf("attr type name: got %q, want %q", atd.Name.Name, "nonempty")
	}
	if len(atd.Fields) != 0 {
		t.Errorf("marker should have 0 fields, got %d", len(atd.Fields))
	}
}

func Test_Parse_ReturnsAttrTypeDeclWithFields(t *testing.T) {
	f := parseFile(t, `
module main
type @path {
    absolute:   bool = false
    must_exist: bool = false
}
`)
	atd, ok := f.Decls[0].(*ast.AttrTypeDecl)
	if !ok {
		t.Fatalf("expected AttrTypeDecl, got %T", f.Decls[0])
	}
	if atd.Name.Name != "path" {
		t.Errorf("attr type name: got %q", atd.Name.Name)
	}
	if len(atd.Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(atd.Fields))
	}
	if atd.Fields[0].Name.Name != "absolute" || atd.Fields[1].Name.Name != "must_exist" {
		t.Errorf("field names: got [%s, %s]",
			atd.Fields[0].Name.Name, atd.Fields[1].Name.Name)
	}
}

func Test_Parse_SeparatesAttrTypeFromRegularTypes(t *testing.T) {
	f := parseFile(t, `
module main
type Step
type @nonempty {}
type User { name: string }
`)
	if len(f.Decls) != 3 {
		t.Fatalf("expected 3 decls, got %d", len(f.Decls))
	}
	if _, ok := f.Decls[0].(*ast.TypeDecl); !ok {
		t.Errorf("decl[0]: expected TypeDecl, got %T", f.Decls[0])
	}
	if _, ok := f.Decls[1].(*ast.AttrTypeDecl); !ok {
		t.Errorf("decl[1]: expected AttrTypeDecl, got %T", f.Decls[1])
	}
	if _, ok := f.Decls[2].(*ast.TypeDecl); !ok {
		t.Errorf("decl[2]: expected TypeDecl, got %T", f.Decls[2])
	}
}

func Test_Parse_TreatsEmptyParensAsArglessAttribute(t *testing.T) {
	f := parseFile(t, `
module main
type X {
    @nonempty()
    v: string
}
`)
	a := f.Decls[0].(*ast.TypeDecl).Fields[0].Attributes[0]
	if len(a.Positionals) != 0 || len(a.Named) != 0 {
		t.Errorf("expected no args, got %d positional, %d named",
			len(a.Positionals), len(a.Named))
	}
}

// real-world snippet
// -----------------------------------------------------------------------------

func Test_Parse_SucceedsOnRealSnippet(t *testing.T) {
	src := `
module main
import "std"

let vps_host = std.secret("vps.host")

type User {
    name: string
    groups: list[string] = []
}

decl create_user(u: User) Step {
    std.user {
        name = u.name
        groups = u.groups
    }
}
`
	f := parseFile(t, src)
	if len(f.Imports) != 1 {
		t.Errorf("expected 1 import, got %d", len(f.Imports))
	}
	if len(f.Decls) != 3 {
		t.Errorf("expected 3 decls, got %d", len(f.Decls))
	}
}

// Error recovery
// -----------------------------------------------------------------------------

// parseErrs parses src and returns the parser errors, tolerating them
// instead of failing like parseFile does.
func parseErrs(t *testing.T, src string) []Error {
	t.Helper()
	l := lex.New("test.scampi", []byte(src))
	p := New(l)
	p.Parse()
	return p.Errors()
}

// parseIfStmt returns nil when its condition fails to parse, and the
// else-if branch dereferenced that without a check. A trailing `else if` is
// a plausible mid-edit state, and it crashed into the BUG banner instead of
// producing a syntax diagnostic.
func Test_ParseIfStmt_ReportsDanglingElseIf(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"bare else if at eof", "module main\n\nif true { } else if\n"},
		{"else if then assign", "module main\n\nif true { } else if = 1\n"},
		{"else if then comma", "module main\n\nif true { } else if ,\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A panic here is the regression: the parser must report, not crash.
			errs := parseErrs(t, tt.src)
			if len(errs) == 0 {
				t.Fatal("expected a syntax error")
			}
		})
	}
}

// An empty interpolation used to yield three errors, all leaking internal
// token-kind names, because parsePrimary consumed the RInterp and desynced
// the parser from the lexer's string state machine.
func Test_ParseInterpString_ReportsEmptyInterpolationOnce(t *testing.T) {
	errs := parseErrs(t, `module main`+"\n\nlet x = \"${}\"\n")

	if len(errs) != 1 {
		t.Fatalf("expected exactly 1 error, got %d: %v", len(errs), errs)
	}
	if !strings.Contains(errs[0].Msg, "empty interpolation") {
		t.Errorf("message should say what to write, got %q", errs[0].Msg)
	}
	for _, e := range errs {
		for _, leak := range []string{"RInterp", "StringEnd", "StringCont"} {
			if strings.Contains(e.Msg, leak) {
				t.Errorf("message leaks the internal token kind %q: %q", leak, e.Msg)
			}
		}
	}
}

// Doc comments
// -----------------------------------------------------------------------------

// docCommentBefore walks raw source bytes, so a multi-line string whose
// last line starts with "//" looked exactly like a doc comment and was
// harvested as one, surfacing as wrong Help text on attribute diagnostics.
func Test_DocCommentBefore_IgnoresStringLiteralContent(t *testing.T) {
	src := "module main\n\nlet a = `\n// fake doc\n`\ntype @x {}\n"

	f := parseFile(t, src)

	for _, d := range f.Decls {
		atd, ok := d.(*ast.AttrTypeDecl)
		if !ok {
			continue
		}
		if atd.Doc != "" {
			t.Errorf("string content harvested as a doc comment: %q", atd.Doc)
		}
	}
}

// The real thing must still work, or the guard above is just a deletion.
func Test_DocCommentBefore_KeepsRealDocComment(t *testing.T) {
	src := "module main\n\n// a real doc comment\ntype @x {}\n"

	f := parseFile(t, src)

	var found bool
	for _, d := range f.Decls {
		atd, ok := d.(*ast.AttrTypeDecl)
		if !ok {
			continue
		}
		found = true
		if atd.Doc != "a real doc comment" {
			t.Errorf("doc: got %q, want %q", atd.Doc, "a real doc comment")
		}
	}
	if !found {
		t.Fatal("no AttrTypeDecl parsed")
	}
}
