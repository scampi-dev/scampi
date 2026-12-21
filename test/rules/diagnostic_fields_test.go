// SPDX-License-Identifier: GPL-3.0-only

package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// blessedHintless lists diagnostics that deliberately carry no hint, keyed by
// their error code with the reason. An error that cannot say what to do about
// itself is usually an error that has not been thought through, so every entry
// here is a claim that there is genuinely nothing useful to add.
//
// event.Info is exempt by kind rather than by entry: an informational message
// is not telling the user something is wrong, so it has nothing to hint at.
var blessedHintless = map[string]string{
	"CodeLangError": "wraps lang pipeline errors and sets Hint dynamically from " +
		"the wrapped error, which the static check cannot see",
}

// Test_Rule_DiagnosticsCarryHints enforces the self-documenting-errors rule
// from CLAUDE.md: a user should be able to reach a valid config by following
// error messages. A message with no hint says what is wrong and not what to
// do, which is the half that does not teach.
func Test_Rule_DiagnosticsCarryHints(t *testing.T) {
	root := repoRoot(t)
	required := []string{"ID", "Text", "Hint"}

	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}

			fset := token.NewFileSet()
			file, perr := parser.ParseFile(fset, p, nil, 0)
			if perr != nil {
				return perr
			}
			rel, _ := filepath.Rel(root, p)

			for _, lit := range diagnosticTemplates(file) {
				keys := literalKeys(lit.tmpl)
				var missing []string
				for _, want := range required {
					if !slices.Contains(keys, want) {
						missing = append(missing, want)
					}
				}
				if len(missing) == 0 {
					continue
				}
				if reason, ok := blessedHintless[literalCode(lit.tmpl)]; ok && slices.Equal(missing, []string{"Hint"}) {
					_ = reason
					continue
				}
				t.Errorf(
					"%s:%d: %s diagnostic is missing %s - add it, or bless the code in "+
						"blessedHintless with the reason there is nothing useful to say",
					rel, fset.Position(lit.tmpl.Lbrace).Line, lit.kind, strings.Join(missing, " and "),
				)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

type diagLiteral struct {
	kind string // "event.Error" or "event.Warning"
	tmpl *ast.CompositeLit
}

// diagnosticTemplates returns the Template literal inside every event.Error
// and event.Warning literal in file. event.Info is skipped by kind.
func diagnosticTemplates(file *ast.File) []diagLiteral {
	var out []diagLiteral
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		kind := selectorName(lit.Type)
		if kind != "event.Error" && kind != "event.Warning" {
			return true
		}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if id, ok := kv.Key.(*ast.Ident); !ok || id.Name != "Template" {
				continue
			}
			if tmpl, ok := kv.Value.(*ast.CompositeLit); ok {
				out = append(out, diagLiteral{kind: kind, tmpl: tmpl})
			}
		}
		return true
	})
	return out
}

func selectorName(e ast.Expr) string {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return pkg.Name + "." + sel.Sel.Name
}

func literalKeys(lit *ast.CompositeLit) []string {
	var keys []string
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				keys = append(keys, id.Name)
			}
		}
	}
	return keys
}

// literalCode returns the identifier used for the ID field, which is how a
// blessed entry is named: the code constant rather than a file and line, so
// moving the error does not silently drop its exemption.
func literalCode(lit *ast.CompositeLit) string {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if id, ok := kv.Key.(*ast.Ident); !ok || id.Name != "ID" {
			continue
		}
		switch v := kv.Value.(type) {
		case *ast.Ident:
			return v.Name
		case *ast.SelectorExpr:
			return v.Sel.Name
		case *ast.CallExpr:
			// errs.Code("literal.string")
			if len(v.Args) == 1 {
				if bl, ok := v.Args[0].(*ast.BasicLit); ok {
					return strings.Trim(bl.Value, `"`)
				}
			}
		}
	}
	return ""
}
