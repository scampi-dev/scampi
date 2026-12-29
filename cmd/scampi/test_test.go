// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/linker"
)

// Diagnostic passthrough
// -----------------------------------------------------------------------------

// Two mocks sharing a name used to report "1 passed, 0 failed" with the
// second one's expectations silently discarded. The linker now rejects the
// collision, and the typed diagnostic has to survive the trip out of
// runLangTestFile, or the test command flattens it into
// "fix the test file" and the user gets no span and no explanation.
func Test_RunLangTestFile_RejectsDuplicateTargetNames(t *testing.T) {
	src := `module main

import "std"
import "std/posix"
import "std/test"
import "std/test/matchers"

let a = test.target_in_memory(
  name = "mock",
  initial = test.InitialState {
    dirs = ["/etc"],
  },
  expect = test.ExpectedState {
    files = {
      "/etc/foo": matchers.has_substring("hello"),
    },
  },
)

let b = test.target_in_memory(
  name = "mock",
  expect = test.ExpectedState {
    files = {
      "/etc/never": matchers.is_present(),
    },
  },
)

std.deploy(name = "smoke", targets = [a, b]) {
  posix.copy {
    dest = "/etc/foo"
    src = std.inline { content = "hello world" }
    perm = "0644"
    owner = "root"
    group = "root"
  }
}
`
	path := writeTestFile(t, "dup_test.scampi", src)
	ctx, _ := newTestCtx(t)
	passed, failed, err := runLangTestFile(ctx, path, controller.Posix{})
	if err == nil {
		t.Fatalf("expected an error for duplicate target names, got %d/%d", passed, failed)
	}

	var dup *linker.DuplicateTargetError
	if !errors.As(err, &dup) {
		t.Fatalf("expected DuplicateTargetError, got %T: %v", err, err)
	}
	if dup.Name != "mock" {
		t.Errorf("name: got %q, want %q", dup.Name, "mock")
	}
	// The test command renders it only if it carries its own diagnostic.
	if _, ok := errors.AsType[diagnostic.Raisable](err); !ok {
		t.Error("error must be Raisable or the test command flattens it")
	}
}

func writeTestScampi(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("module main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func Test_FindTestFiles_FindsTestsInDirectory(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "a_test.scampi")
	writeTestScampi(t, want)
	writeTestScampi(t, filepath.Join(dir, "b.scampi"))

	got, err := findTestFiles(dir)
	if err != nil {
		t.Fatalf("findTestFiles(dir): %v", err)
	}
	if !slices.Equal(got, []string{want}) {
		t.Errorf("findTestFiles(dir) = %v, want [%s]", got, want)
	}
}

func Test_FindTestFiles_WalksRecursiveTree(t *testing.T) {
	dir := t.TempDir()
	top := filepath.Join(dir, "top_test.scampi")
	nested := filepath.Join(dir, "sub", "nested_test.scampi")
	hidden := filepath.Join(dir, ".hidden", "secret_test.scampi")
	writeTestScampi(t, top)
	writeTestScampi(t, nested)
	writeTestScampi(t, hidden)

	got, err := findTestFiles(dir + "/...")
	if err != nil {
		t.Fatalf("findTestFiles(dir/...): %v", err)
	}
	if !slices.Contains(got, top) || !slices.Contains(got, nested) {
		t.Errorf("findTestFiles(dir/...) = %v, want top and nested tests", got)
	}
	if slices.Contains(got, hidden) {
		t.Errorf("findTestFiles(dir/...) = %v, hidden dir must be skipped", got)
	}
}

func Test_FindTestFiles_ReturnsExplicitPath(t *testing.T) {
	explicit := filepath.Join(t.TempDir(), "single.scampi")

	got, err := findTestFiles(explicit)
	if err != nil {
		t.Fatalf("findTestFiles(file): %v", err)
	}
	if !slices.Equal(got, []string{explicit}) {
		t.Errorf("findTestFiles(file) = %v, want [%s]", got, explicit)
	}
}

func Test_TestCommand_ReportsNoTestFiles(t *testing.T) {
	dir := t.TempDir()

	_, _, code, _ := runRoot(t, "--ascii", "test", dir)
	if code != 1 {
		t.Errorf("scampi test <empty dir> exit = %d, want 1", code)
	}
}
