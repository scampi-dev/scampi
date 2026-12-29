// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_ScanProfileFlag_FindsEqualsValue(t *testing.T) {
	args := []string{"scampi", "--cpuprofile=/tmp/cpu.out", "apply"}
	if got := scanProfileFlag(args, "--cpuprofile"); got != "/tmp/cpu.out" {
		t.Errorf("scanProfileFlag equals form = %q, want /tmp/cpu.out", got)
	}
}

func Test_ScanProfileFlag_FindsSpaceValue(t *testing.T) {
	args := []string{"scampi", "apply", "--trace", "/tmp/trace.out"}
	if got := scanProfileFlag(args, "--trace"); got != "/tmp/trace.out" {
		t.Errorf("scanProfileFlag space form = %q, want /tmp/trace.out", got)
	}
}

func Test_ScanProfileFlag_ReturnsEmptyWhenAbsent(t *testing.T) {
	if got := scanProfileFlag([]string{"scampi", "apply"}, "--memprofile"); got != "" {
		t.Errorf("scanProfileFlag absent = %q, want empty", got)
	}
	// A trailing flag with no following value has nothing to return.
	if got := scanProfileFlag([]string{"scampi", "--trace"}, "--trace"); got != "" {
		t.Errorf("scanProfileFlag trailing = %q, want empty", got)
	}
}

func Test_StartProfiling_CreatesProfileFiles(t *testing.T) {
	dir := t.TempDir()
	cpu := filepath.Join(dir, "cpu.out")
	mem := filepath.Join(dir, "mem.out")
	trace := filepath.Join(dir, "trace.out")

	args := []string{
		"scampi",
		"--cpuprofile=" + cpu,
		"--memprofile", mem,
		"--trace=" + trace,
	}
	if err := startProfiling(args); err != nil {
		t.Fatalf("startProfiling: %v", err)
	}
	stopProfiling()

	for _, p := range []string{cpu, mem, trace} {
		info, err := os.Stat(p)
		if err != nil {
			t.Errorf("profile file %s: %v", p, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("profile file %s is empty", p)
		}
	}
}

func Test_StartProfiling_ReportsUnwritableCPUPath(t *testing.T) {
	defer stopProfiling()

	bad := filepath.Join(t.TempDir(), "missing-dir", "cpu.out")
	err := startProfiling([]string{"scampi", "--cpuprofile=" + bad})
	if err == nil {
		t.Fatal("startProfiling with unwritable --cpuprofile: want error, got nil")
	}
	if !strings.Contains(err.Error(), "--cpuprofile") {
		t.Errorf("startProfiling error = %q, want --cpuprofile named", err)
	}
}
