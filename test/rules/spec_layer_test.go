// SPDX-License-Identifier: GPL-3.0-only

package rules

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// langPrefix is the whole frontend: lexer through evaluator.
const langPrefix = "scampi.dev/scampi/internal/lang/"

// Test_Rule_SpecBansLangImports keeps spec the shared bottom layer. A single
// lang/eval reference in spec infects every consumer transitively, which is how
// target and render ended up depending on the evaluator (#315). The two
// downstream packages are listed explicitly because they are the ones with no
// business knowing the frontend exists at all.
func Test_Rule_SpecBansLangImports(t *testing.T) {
	roots := []string{
		"scampi.dev/scampi/internal/spec",
		"scampi.dev/scampi/internal/target/local",
		"scampi.dev/scampi/internal/render/cli",
	}

	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps,
		Dir:  repoRoot(t),
	}
	pkgs, err := packages.Load(cfg, roots...)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != len(roots) {
		t.Fatalf("loaded %d packages, want %d", len(pkgs), len(roots))
	}

	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			t.Fatalf("%s: %v", pkg.PkgPath, pkg.Errors)
		}
		var found []string
		collectLangDeps(pkg, make(map[string]bool), &found)
		if len(found) == 0 {
			continue
		}
		slices.Sort(found)
		t.Errorf(
			"%s depends on the language frontend: %s\n"+
				"move the shared types below spec, or the lang-aware ones above it",
			pkg.PkgPath, strings.Join(slices.Compact(found), ", "),
		)
	}
}

func collectLangDeps(pkg *packages.Package, seen map[string]bool, found *[]string) {
	if seen[pkg.PkgPath] {
		return
	}
	seen[pkg.PkgPath] = true

	for path, imp := range pkg.Imports {
		if strings.HasPrefix(path, langPrefix) {
			*found = append(*found, path)
			continue
		}
		collectLangDeps(imp, seen, found)
	}
}
