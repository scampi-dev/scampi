// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const unformattedSrc = "module   main\n\nimport \"std\"\nimport   \"std/local\"\n"
const formattedSrc = "module main\n\nimport \"std\"\nimport \"std/local\"\n"

func writeScampiFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func Test_Fmt_FormatsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.scampi")
	writeScampiFile(t, path, unformattedSrc)

	out, _, code, err := runRoot(t, "fmt", path)
	if code != 0 {
		t.Fatalf("fmt exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	got, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(got) != formattedSrc {
		t.Errorf("formatted file = %q, want %q", got, formattedSrc)
	}
}

func Test_Fmt_ShowsUnformattedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.scampi")
	writeScampiFile(t, path, unformattedSrc)

	out, _, code, _ := runRoot(t, "fmt", "--list", path)
	if code != 1 {
		t.Errorf("fmt --list exit = %d, want 1 (changes pending)", code)
	}
	if !strings.Contains(out+filepath.Base(path), "a.scampi") {
		t.Errorf("fmt --list should name the file, got:\n%s", out)
	}
	got, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(got) != unformattedSrc {
		t.Errorf("fmt --list must not write, file = %q", got)
	}
}

func Test_Fmt_HandlesFormattedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.scampi")
	writeScampiFile(t, path, formattedSrc)

	out, _, code, err := runRoot(t, "fmt", "--list", path)
	if code != 0 {
		t.Fatalf("fmt --list on formatted file exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
}

func Test_Fmt_ReportsMissingPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.scampi")

	_, _, code, err := runRoot(t, "fmt", missing)
	if code != 1 {
		t.Errorf("fmt missing path exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "cannot access") {
		t.Errorf("fmt missing path error = %v, want cannot-access notice", err)
	}
}

func Test_Fmt_FormatsDirectoryRecursively(t *testing.T) {
	root := t.TempDir()
	top := filepath.Join(root, "top.scampi")
	nested := filepath.Join(root, "sub", "nested.scampi")
	excluded := filepath.Join(root, "sub", "x_test.scampi")
	writeScampiFile(t, top, unformattedSrc)
	writeScampiFile(t, nested, unformattedSrc)
	writeScampiFile(t, excluded, unformattedSrc)

	_, _, code, err := runRoot(t, "fmt", root+"/...")
	if code != 0 {
		t.Fatalf("fmt dir/... exit = %d (err=%v), want 0", code, err)
	}
	for _, p := range []string{top, nested} {
		got, rerr := os.ReadFile(p)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if string(got) != formattedSrc {
			t.Errorf("%s not formatted: %q", p, got)
		}
	}
	got, rerr := os.ReadFile(excluded)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(got) != unformattedSrc {
		t.Errorf("_test.scampi must be skipped by recursive fmt, file = %q", got)
	}
}

func Test_Fmt_FormatsDirectoryFlat(t *testing.T) {
	root := t.TempDir()
	top := filepath.Join(root, "top.scampi")
	nested := filepath.Join(root, "sub", "nested.scampi")
	writeScampiFile(t, top, unformattedSrc)
	writeScampiFile(t, nested, unformattedSrc)

	_, _, code, err := runRoot(t, "fmt", root)
	if code != 0 {
		t.Fatalf("fmt dir exit = %d (err=%v), want 0", code, err)
	}
	got, rerr := os.ReadFile(top)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(got) != formattedSrc {
		t.Errorf("flat fmt did not format %s: %q", top, got)
	}
	got, rerr = os.ReadFile(nested)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(got) != unformattedSrc {
		t.Errorf("flat fmt must not recurse, nested file = %q", got)
	}
}
