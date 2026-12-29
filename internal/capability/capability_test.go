// SPDX-License-Identifier: GPL-3.0-only

package capability

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

func Test_Capability_HasAllRequiresEveryFlag(t *testing.T) {
	if !POSIX.HasAll(Filesystem | Command) {
		t.Error("POSIX should have all of Filesystem|Command")
	}
	if POSIX.HasAll(Pkg) {
		t.Error("POSIX should not have Pkg")
	}
	if !None.HasAll(0) {
		t.Error("None should trivially have all of nothing")
	}
	if None.HasAll(Filesystem) {
		t.Error("None should not have Filesystem")
	}
}

func Test_Capability_HasAnyMatchesOverlap(t *testing.T) {
	if !POSIX.HasAny(Pkg | Command) {
		t.Error("POSIX should have any of Pkg|Command (Command overlaps)")
	}
	if POSIX.HasAny(Pkg | Service) {
		t.Error("POSIX should have none of Pkg|Service")
	}
	if None.HasAny(Filesystem) {
		t.Error("None should have any of nothing")
	}
}

func Test_Capability_StringReturnsFlagNames(t *testing.T) {
	tests := []struct {
		c    Capability
		want string
	}{
		{0, "None"},
		{POSIX, "POSIX"},
		{Filesystem, "Filesystem"},
		{Filesystem | Pkg, "Filesystem, Pkg"},
		{Capability(0b1 << 15), "Capability(32768)"},
	}

	for _, tt := range tests {
		if got := tt.c.String(); got != tt.want {
			t.Errorf("Capability(%d).String() = %q, want %q", tt.c, got, tt.want)
		}
	}
}

func Test_Capability_StringReturnsEveryFlagName(t *testing.T) {
	// Derive every single-bit flag declared in the iota const block of
	// capability.go so adding a new flag without a String() case actually fails.
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "capability.go", nil, 0)
	if err != nil {
		t.Fatalf("parse capability.go: %v", err)
	}
	var declared []string
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		isIotaBlock := false
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, v := range vs.Values {
				ast.Inspect(v, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && id.Name == "iota" {
						isIotaBlock = true
					}
					return true
				})
			}
		}
		if !isIotaBlock {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, name := range vs.Names {
				if name.Name != "_" {
					declared = append(declared, name.Name)
				}
			}
		}
	}
	if len(declared) == 0 {
		t.Fatal("failed to find iota capability flags in capability.go")
	}

	parts := strings.Split(All.String(), ", ")
	if len(parts) != len(declared) {
		t.Errorf("All.String() returned %d parts (%q), want %d declared flags (%v)",
			len(parts), All.String(), len(declared), declared)
	}
	for _, name := range declared {
		if !slices.Contains(parts, name) {
			t.Errorf("All.String() = %q, missing declared flag %q", All.String(), name)
		}
	}
}
