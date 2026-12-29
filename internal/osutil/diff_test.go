// SPDX-License-Identifier: GPL-3.0-only

package osutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_ResolveDiffTool_ReturnsDefault(t *testing.T) {
	t.Setenv("SCAMPI_DIFFTOOL", "")
	t.Setenv("DIFFTOOL", "")
	t.Setenv("EDITOR", "")

	if got := ResolveDiffTool(); got != "diff" {
		t.Errorf("ResolveDiffTool = %q, want %q", got, "diff")
	}
}

func Test_ResolveDiffTool_RespectsEnvPrecedence(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"scampi difftool wins", map[string]string{
			"SCAMPI_DIFFTOOL": "scampi-tool", "DIFFTOOL": "diff-tool", "EDITOR": "editor",
		}, "scampi-tool"},
		{"difftool next", map[string]string{
			"SCAMPI_DIFFTOOL": "", "DIFFTOOL": "diff-tool", "EDITOR": "editor",
		}, "diff-tool"},
		{"editor last", map[string]string{
			"SCAMPI_DIFFTOOL": "", "DIFFTOOL": "", "EDITOR": "editor",
		}, "editor"},
	}

	for _, tt := range tests {
		for k, v := range tt.env {
			t.Setenv(k, v)
		}
		if got := ResolveDiffTool(); got != tt.want {
			t.Errorf("%s: ResolveDiffTool = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func Test_RunDiffTool_SucceedsWhenToolSucceeds(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.txt")
	if err := RunDiffTool(t.Context(), "true", dest, []byte("old\n"), []byte("new\n")); err != nil {
		t.Fatalf("RunDiffTool(true): %v", err)
	}
}

func Test_RunDiffTool_SucceedsOnDiffExitOne(t *testing.T) {
	// diff(1) exits 1 when the files differ; that is the expected path,
	// not an error.
	dest := filepath.Join(t.TempDir(), "out.txt")
	if err := RunDiffTool(t.Context(), "diff", dest, []byte("old\n"), []byte("new\n")); err != nil {
		t.Fatalf("RunDiffTool(diff): %v", err)
	}
}

func Test_RunDiffTool_ReportsToolFailure(t *testing.T) {
	script := filepath.Join(t.TempDir(), "fail-diff")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out.txt")

	err := RunDiffTool(t.Context(), script, dest, []byte("old\n"), []byte("new\n"))
	if err == nil {
		t.Fatal("RunDiffTool with exit-3 tool: want error, got nil")
	}
	if !strings.Contains(err.Error(), "diff tool") {
		t.Errorf("error %q should name the diff tool failure", err)
	}
}

func Test_RunDiffTool_ReportsMissingTool(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.txt")
	err := RunDiffTool(t.Context(), "scampi-no-such-difftool", dest, []byte("a"), []byte("b"))
	if err == nil {
		t.Fatal("RunDiffTool with missing tool: want error, got nil")
	}
}

func Test_RunDiffTool_ReportsTempDirFailure(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "does-not-exist"))
	dest := filepath.Join(t.TempDir(), "out.txt")

	err := RunDiffTool(t.Context(), "true", dest, []byte("a"), []byte("b"))
	if err == nil {
		t.Fatal("RunDiffTool with bad TMPDIR: want error, got nil")
	}
	if !strings.Contains(err.Error(), "creating temp dir") {
		t.Errorf("error %q should report temp dir creation", err)
	}
}
