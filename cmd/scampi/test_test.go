// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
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
