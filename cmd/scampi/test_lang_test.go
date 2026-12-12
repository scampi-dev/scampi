// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/diagnostic/result"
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

// Unverified expectations
// -----------------------------------------------------------------------------

// A mock carrying expectations that no deploy targets is never Created, so
// nothing registers it and the verify loop cannot see it. Silently skipping
// it means a typo in a targets list disables a test's assertions while the
// run still reports passed.
func Test_RunLangTestFile_ReportsUnusedMock(t *testing.T) {
	src := `module main

import "std"
import "std/posix"
import "std/test"
import "std/test/matchers"

let used = test.target_in_memory(
  name = "used",
  initial = test.InitialState {
    dirs = ["/etc"],
  },
  expect = test.ExpectedState {
    files = {
      "/etc/foo": matchers.has_substring("hello"),
    },
  },
)

let forgotten = test.target_in_memory(
  name = "forgotten",
  expect = test.ExpectedState {
    files = {
      "/etc/never": matchers.is_present(),
    },
  },
)

std.deploy(name = "smoke", targets = [used]) {
  posix.copy {
    dest = "/etc/foo"
    src = posix.source_inline { content = "hello world" }
    perm = "0644"
    owner = "root"
    group = "root"
  }
}
`
	path := writeTestFile(t, "unused_test.scampi", src)
	ctx, displ := newTestCtx(t)
	passed, failed, err := runLangTestFile(ctx, path, controller.Posix{})
	if err != nil {
		t.Fatalf("runLangTestFile: %v", err)
	}
	if failed != 1 {
		t.Errorf("want 1 failed for the unused mock, got %d/%d (diags=%d)",
			passed, failed, len(displ.events))
	}
	if passed != 1 {
		t.Errorf("the used mock should still pass, got %d passed", passed)
	}
}

// A mock with no expectations at all is a deliberate placeholder, not a
// broken test, so leaving it out of every deploy must stay silent.
func Test_RunLangTestFile_IgnoresUnusedMockWithoutExpect(t *testing.T) {
	src := `module main

import "std"
import "std/posix"
import "std/test"
import "std/test/matchers"

let used = test.target_in_memory(
  name = "used",
  initial = test.InitialState {
    dirs = ["/etc"],
  },
  expect = test.ExpectedState {
    files = {
      "/etc/foo": matchers.has_substring("hello"),
    },
  },
)

let spare = test.target_in_memory(name = "spare")

std.deploy(name = "smoke", targets = [used]) {
  posix.copy {
    dest = "/etc/foo"
    src = posix.source_inline { content = "hello world" }
    perm = "0644"
    owner = "root"
    group = "root"
  }
}
`
	path := writeTestFile(t, "spare_test.scampi", src)
	ctx, _ := newTestCtx(t)
	passed, failed, err := runLangTestFile(ctx, path, controller.Posix{})
	if err != nil {
		t.Fatalf("runLangTestFile: %v", err)
	}
	if passed != 1 || failed != 0 {
		t.Errorf("want 1 passed / 0 failed, got %d/%d", passed, failed)
	}
}
