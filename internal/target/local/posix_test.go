// SPDX-License-Identifier: GPL-3.0-only

package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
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
// Test_FileDigest_MatchesKnownHash pins the digest against a value computed
// elsewhere, so a wrong algorithm or encoding cannot agree with itself.
func Test_FileDigest_MatchesKnownHash(t *testing.T) {
	var tgt POSIXTarget
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := tgt.FileDigest(t.Context(), path)
	if err != nil {
		t.Fatalf("FileDigest: %v", err)
	}
	// sha256("hello"), same value sha256sum and openssl print.
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got != want {
		t.Errorf("digest: got %q, want %q", got, want)
	}
}

// Test_FileDigest_ReportsMissingFile keeps absent distinguishable from empty:
// an empty file has a digest, a missing one has an error.
func Test_FileDigest_ReportsMissingFile(t *testing.T) {
	var tgt POSIXTarget

	if _, err := tgt.FileDigest(t.Context(), filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected an error for a missing path")
	}

	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := tgt.FileDigest(t.Context(), empty)
	if err != nil {
		t.Fatalf("FileDigest on an empty file: %v", err)
	}
	const wantEmpty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got != wantEmpty {
		t.Errorf("empty-file digest: got %q, want %q", got, wantEmpty)
	}
}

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
