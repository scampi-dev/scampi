// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/diagnostic/result"
	"scampi.dev/scampi/internal/linker"
)

// nopDisplayer satisfies diagnostic.Output, capturing events and no-opping the
// one-shot renders. Used in unit tests where we only care about the structured
// (passed, failed, err) return values, not terminal output.
type nopDisplayer struct {
	events []event.Event
}

func (d *nopDisplayer) RenderEvent(e event.Event) {
	d.events = append(d.events, e)
}
func (d *nopDisplayer) RenderSummary(result.Execution, bool) {}
func (d *nopDisplayer) RenderPlan(result.Plan)               {}
func (d *nopDisplayer) RenderInspect(result.Inspect)         {}
func (d *nopDisplayer) RenderLegend()                        {}

var _ diagnostic.Output = (*nopDisplayer)(nil)

// writeTestFile writes content to a temp file and returns the path.
func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func newTestCtx(t *testing.T) (diagnostic.Ctx, *nopDisplayer) {
	displ := &nopDisplayer{}
	em := diagnostic.NewEmitter(diagnostic.Policy{}, displ)
	return diagnostic.NewCtx(t.Context(), em), displ
}

func Test_RunLangTestFile_ReportsPassOnMatch(t *testing.T) {
	src := `module main

import "std"
import "std/posix"
import "std/test"
import "std/test/matchers"

let mock = test.target_in_memory(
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

std.deploy(name = "smoke", targets = [mock]) {
  posix.copy {
    dest = "/etc/foo"
    src = posix.source_inline { content = "hello world" }
    perm = "0644"
    owner = "root"
    group = "root"
  }
}
`
	path := writeTestFile(t, "smoke_test.scampi", src)
	ctx, displ := newTestCtx(t)
	passed, failed, err := runLangTestFile(
		ctx,
		path,
		controller.Posix{},
	)
	if err != nil {
		for _, d := range displ.events {
			t.Logf("diag: %+v", d)
		}
		t.Fatalf("runLangTestFile: %v", err)
	}
	if passed != 1 || failed != 0 {
		t.Errorf("want 1 passed / 0 failed, got %d/%d (diags=%d)",
			passed, failed, len(displ.events))
	}
}

// Test that a _test.scampi file with the same module name as a sibling
// .scampi file can call non-pub functions from that sibling. This is
// the same-package test model (like Go). Regression test: the sibling
// loading guard used <= 1 which bailed when the entry file was a test
// file (excluded from readModuleDir).
func Test_RunLangTestFile_LoadsSiblingModule(t *testing.T) {
	dir := t.TempDir()

	// Sibling module file with a non-pub function.
	apiSrc := `module mymod

import "std"
import "std/posix"

func write_foo(content: string) std.Step {
  return posix.copy {
    dest = "/etc/foo"
    src = posix.source_inline { content = content }
    perm = "0644"
    owner = "root"
    group = "root"
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, "api.scampi"), []byte(apiSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// Test file: same module, calls sibling's non-pub function.
	testSrc := `module mymod

import "std"
import "std/posix"
import "std/test"
import "std/test/matchers"

let mock = test.target_in_memory(
  name = "mock",
  initial = test.InitialState {
    dirs = ["/etc"],
  },
  expect = test.ExpectedState {
    files = {
      "/etc/foo": matchers.has_exact_content("hello"),
    },
  },
)

std.deploy(name = "smoke", targets = [mock]) {
  write_foo(content = "hello")
}
`
	testPath := filepath.Join(dir, "api_test.scampi")
	if err := os.WriteFile(testPath, []byte(testSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, displ := newTestCtx(t)
	passed, failed, err := runLangTestFile(
		ctx,
		testPath,
		controller.Posix{},
	)
	if err != nil {
		for _, d := range displ.events {
			t.Logf("diag: %+v", d)
		}
		t.Fatalf("runLangTestFile: %v", err)
	}
	if passed != 1 || failed != 0 {
		t.Errorf("want 1 passed / 0 failed, got %d/%d", passed, failed)
	}
}

func Test_RunLangTestFile_ReportsFailOnMismatch(t *testing.T) {
	src := `module main

import "std"
import "std/posix"
import "std/test"
import "std/test/matchers"

let mock = test.target_in_memory(
  name = "mock",
  initial = test.InitialState {
    dirs = ["/etc"],
  },
  expect = test.ExpectedState {
    files = {
      "/etc/foo": matchers.has_exact_content("EXPECTED"),
    },
  },
)

std.deploy(name = "fail", targets = [mock]) {
  posix.copy {
    dest = "/etc/foo"
    src = posix.source_inline { content = "ACTUAL" }
    perm = "0644"
    owner = "root"
    group = "root"
  }
}
`
	path := writeTestFile(t, "fail_test.scampi", src)
	ctx, displ := newTestCtx(t)
	passed, failed, err := runLangTestFile(
		ctx,
		path,
		controller.Posix{},
	)
	if err != nil {
		t.Fatalf("runLangTestFile: %v", err)
	}
	if passed != 0 || failed != 1 {
		t.Errorf("want 0 passed / 1 failed, got %d/%d", passed, failed)
	}
	if len(displ.events) == 0 {
		t.Errorf("expected at least one TestFail diagnostic")
	}
}

// Two mocks sharing a name used to report "1 passed, 0 failed" with the
// second one's expectations silently discarded. The linker now rejects the
// collision, and the typed diagnostic has to survive the trip out of
// runLangTestFile so the test command can render it.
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
    src = posix.source_inline { content = "hello world" }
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
