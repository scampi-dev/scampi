// SPDX-License-Identifier: GPL-3.0-only

package local

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"scampi.dev/scampi/internal/target"
)

func Test_RunCommand_ReturnsStdoutOnSuccess(t *testing.T) {
	var tgt POSIXTarget
	result, err := tgt.RunCommand(t.Context(), "echo hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("expected exit 0, got %d", result.ExitCode)
	}
	if result.Stdout != "hello\n" {
		t.Fatalf("expected stdout %q, got %q", "hello\n", result.Stdout)
	}
}

func Test_RunCommand_ReturnsNonZeroExitOnFailure(t *testing.T) {
	var tgt POSIXTarget
	result, err := tgt.RunCommand(t.Context(), "false")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ExitCode == 0 {
		t.Fatal("expected non-zero exit code")
	}
}

func Test_RunCommand_ReturnsStderr(t *testing.T) {
	var tgt POSIXTarget
	result, err := tgt.RunCommand(t.Context(), "echo oops >&2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("expected exit 0, got %d", result.ExitCode)
	}
	if result.Stderr != "oops\n" {
		t.Fatalf("expected stderr %q, got %q", "oops\n", result.Stderr)
	}
}

func Test_RunCommand_HonorsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var tgt POSIXTarget
	_, err := tgt.RunCommand(ctx, "sleep 60")
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
}

// A cancelled command must keep context.Canceled in the chain. The engine
// classifies errors with errors.Is, so losing it turns a Ctrl-C into a
// "BUG in scampi" panic.
func Test_RunCommand_PreservesCancellationCause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())

	var tgt POSIXTarget
	done := make(chan error, 1)
	go func() {
		_, err := tgt.RunCommand(ctx, "sleep 60")
		done <- err
	}()

	cancel()
	err := <-done

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost from the error chain: %v", err)
	}
}

// Error normalization
// -----------------------------------------------------------------------------

// Local must report the same sentinels as the ssh and mem targets, or
// target.IsNotExist is false for a missing file and step code hands the
// engine an error it cannot classify.
func Test_Local_ReportsNotExistSentinel(t *testing.T) {
	var tgt POSIXTarget
	dir := t.TempDir()
	missing := filepath.Join(dir, "nope")
	nested := filepath.Join(missing, "child")

	tests := []struct {
		name string
		call func() error
	}{
		{"ReadFile", func() error {
			_, err := tgt.ReadFile(t.Context(), missing)
			return err
		}},
		{"ReadDir", func() error {
			_, err := tgt.ReadDir(t.Context(), missing)
			return err
		}},
		{"Readlink", func() error {
			_, err := tgt.Readlink(t.Context(), missing)
			return err
		}},
		{"Remove", func() error { return tgt.Remove(t.Context(), missing) }},
		{"Chmod", func() error { return tgt.Chmod(t.Context(), missing, 0o644) }},
		{"WriteFile", func() error { return tgt.WriteFile(t.Context(), nested, []byte("x")) }},
		{"Symlink", func() error { return tgt.Symlink(t.Context(), dir, nested) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			if err == nil {
				t.Fatal("expected an error for a missing path")
			}
			if !target.IsNotExist(err) {
				t.Errorf("target.IsNotExist false for %v", err)
			}
			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("os error dropped from the chain: %v", err)
			}
		})
	}
}

// The path must survive normalization: a bare sentinel tells the user a path
// does not exist without saying which one.
func Test_Local_KeepsPathInNormalizedError(t *testing.T) {
	var tgt POSIXTarget
	missing := filepath.Join(t.TempDir(), "nope")

	_, err := tgt.ReadFile(t.Context(), missing)
	if err == nil {
		t.Fatal("expected an error for a missing path")
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error should name the path, got %v", err)
	}
}
