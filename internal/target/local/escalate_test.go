// SPDX-License-Identifier: GPL-3.0-only

package local

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"scampi.dev/scampi/internal/target"
	"scampi.dev/scampi/internal/target/pkgmgr"
	"scampi.dev/scampi/internal/target/posix"
)

// newCaptureTarget creates a POSIXTarget whose escalation tool is a
// shell script that records its arguments to a log file instead of
// executing them.  The returned function reads the log.
func newCaptureTarget(t *testing.T) (POSIXTarget, func() string) {
	t.Helper()
	dir := t.TempDir()
	logFile := filepath.Join(dir, "cmd.log")
	script := filepath.Join(dir, "escalate")

	err := os.WriteFile(script, []byte(
		"#!/bin/sh\necho \"$*\" >> "+logFile+"\n",
	), 0o755)
	if err != nil {
		t.Fatal(err)
	}

	tgt := POSIXTarget{Base: posix.Base{Escalate: script}}
	tgt.Runner = tgt.RunCommand
	readLog := func() string {
		data, _ := os.ReadFile(logFile)
		return strings.TrimSpace(string(data))
	}
	return tgt, readLog
}

// newFailTarget creates a POSIXTarget whose escalation tool always
// fails with exit 1 and writes "denied" to stderr.
func newFailTarget(t *testing.T) POSIXTarget {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fail")

	err := os.WriteFile(script, []byte(
		"#!/bin/sh\necho 'denied' >&2\nexit 1\n",
	), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	tgt := POSIXTarget{Base: posix.Base{Escalate: script}}
	tgt.Runner = tgt.RunCommand
	return tgt
}

// Stat escalation fallback
// -----------------------------------------------------------------------------

func newStatTarget(t *testing.T, output string) (POSIXTarget, func() string) {
	t.Helper()
	dir := t.TempDir()
	logFile := filepath.Join(dir, "cmd.log")
	script := filepath.Join(dir, "escalate")

	err := os.WriteFile(script, []byte(
		"#!/bin/sh\necho \"$*\" >> "+logFile+"\necho '"+output+"'\n",
	), 0o755)
	if err != nil {
		t.Fatal(err)
	}

	tgt := POSIXTarget{Base: posix.Base{Escalate: script}}
	tgt.Runner = tgt.RunCommand
	readLog := func() string {
		data, _ := os.ReadFile(logFile)
		return strings.TrimSpace(string(data))
	}
	return tgt, readLog
}

// Command construction (capture script records args)
// -----------------------------------------------------------------------------

func Test_EscalatedReadFile_FormatsCatCommand(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	_, err := tgt.escalatedReadFile(t.Context(), "/etc/shadow")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := readLog(), "cat /etc/shadow"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func Test_EscalatedWriteFile_CopiesFromStaging(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	err := tgt.escalatedWriteFile(t.Context(), "/etc/config", []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	got := readLog()
	if !strings.HasPrefix(got, "cp /tmp/.scampi-") {
		t.Fatalf("expected cp from staging path, got %q", got)
	}
	if !strings.HasSuffix(got, " /etc/config") {
		t.Fatalf("expected destination /etc/config, got %q", got)
	}
}

func Test_EscalatedRemove_FormatsRmCommand(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	err := tgt.escalatedRemove(t.Context(), "/etc/config")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := readLog(), "rm /etc/config"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func Test_EscalatedChmod_FormatsChmodCommand(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	err := tgt.escalatedChmod(t.Context(), "/etc/config", 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := readLog(), "chmod 0755 /etc/config"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func Test_EscalatedChown_FormatsChownCommand(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	err := tgt.escalatedChown(t.Context(), "/etc/config", target.Owner{User: "root", Group: "wheel"})
	if err != nil {
		t.Fatal(err)
	}
	want := "chown root:wheel /etc/config"
	if got := readLog(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func Test_EscalatedSymlink_FormatsLnCommand(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	err := tgt.escalatedSymlink(t.Context(), "/usr/bin/vim", "/usr/local/bin/vi")
	if err != nil {
		t.Fatal(err)
	}
	want := "ln -sfn /usr/bin/vim /usr/local/bin/vi"
	if got := readLog(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Error types on failure
// -----------------------------------------------------------------------------

func Test_EscalatedRemove_ReturnsEscalationError(t *testing.T) {
	tgt := newFailTarget(t)
	err := tgt.escalatedRemove(t.Context(), "/etc/config")

	var escErr target.EscalationError
	if !errors.As(err, &escErr) {
		t.Fatalf("expected EscalationError, got %T: %v", err, err)
	}
	if escErr.Op != "rm" {
		t.Fatalf("expected op %q, got %q", "rm", escErr.Op)
	}
	if escErr.Path != "/etc/config" {
		t.Fatalf("expected path %q, got %q", "/etc/config", escErr.Path)
	}
	if escErr.ExitCode != 1 {
		t.Fatalf("expected exit 1, got %d", escErr.ExitCode)
	}
	if !strings.Contains(escErr.Stderr, "denied") {
		t.Fatalf("expected stderr containing 'denied', got %q", escErr.Stderr)
	}
}

func Test_EscalatedReadFile_ReturnsEscalationError(t *testing.T) {
	tgt := newFailTarget(t)
	_, err := tgt.escalatedReadFile(t.Context(), "/etc/shadow")

	var escErr target.EscalationError
	if !errors.As(err, &escErr) {
		t.Fatalf("expected EscalationError, got %T: %v", err, err)
	}
	if escErr.Op != "cat" {
		t.Fatalf("expected op %q, got %q", "cat", escErr.Op)
	}
}

func Test_InstallPkgs_ReturnsNoEscalationErrorWhenNoTool(t *testing.T) {
	var tgt POSIXTarget
	tgt.Runner = tgt.RunCommand
	tgt.PkgBackend = &pkgmgr.Backend{
		Kind:      pkgmgr.Apk,
		Install:   "apk add %s",
		NeedsRoot: true,
	}

	err := tgt.InstallPkgs(t.Context(), []string{"curl"})

	var noEsc target.NoEscalationError
	if !errors.As(err, &noEsc) {
		t.Fatalf("expected NoEscalationError, got %T: %v", err, err)
	}
	if noEsc.Op != "apk install" {
		t.Fatalf("expected op %q, got %q", "apk install", noEsc.Op)
	}
}

func Test_RemovePkgs_ReturnsNoEscalationErrorWhenNoTool(t *testing.T) {
	var tgt POSIXTarget
	tgt.Runner = tgt.RunCommand
	tgt.PkgBackend = &pkgmgr.Backend{
		Kind:      pkgmgr.Apt,
		Remove:    "apt-get remove -y %s",
		NeedsRoot: true,
	}

	err := tgt.RemovePkgs(t.Context(), []string{"nginx"})

	var noEsc target.NoEscalationError
	if !errors.As(err, &noEsc) {
		t.Fatalf("expected NoEscalationError, got %T: %v", err, err)
	}
	if noEsc.Op != "apt remove" {
		t.Fatalf("expected op %q, got %q", "apt remove", noEsc.Op)
	}
}

func Test_InstallPkgs_SucceedsWhenRoot(t *testing.T) {
	tgt, _ := newCaptureTarget(t)
	tgt.IsRoot = true
	tgt.PkgBackend = &pkgmgr.Backend{
		Install:   "echo install %s",
		NeedsRoot: true,
	}

	err := tgt.InstallPkgs(t.Context(), []string{"curl"})
	if err != nil {
		t.Fatalf("expected no error when root, got: %v", err)
	}
}

// Package manager escalation
// -----------------------------------------------------------------------------

func Test_InstallPkgs_UsesEscalationTool(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	tgt.PkgBackend = &pkgmgr.Backend{
		Install:   "echo install %s",
		NeedsRoot: true,
	}

	err := tgt.InstallPkgs(t.Context(), []string{"nginx"})
	if err != nil {
		t.Fatal(err)
	}

	cmd := readLog()
	if !strings.Contains(cmd, "echo install") {
		t.Fatalf("expected escalated install, got: %q", cmd)
	}
}

func Test_RemovePkgs_UsesEscalationTool(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	tgt.PkgBackend = &pkgmgr.Backend{
		Remove:    "echo remove %s",
		NeedsRoot: true,
	}

	err := tgt.RemovePkgs(t.Context(), []string{"nginx"})
	if err != nil {
		t.Fatal(err)
	}

	cmd := readLog()
	if !strings.Contains(cmd, "echo remove") {
		t.Fatalf("expected escalated remove, got: %q", cmd)
	}
}

func Test_InstallPkgs_NoEscalationWithoutNeedsRoot(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	tgt.PkgBackend = &pkgmgr.Backend{
		Install:   "echo install %s",
		NeedsRoot: false,
	}

	err := tgt.InstallPkgs(t.Context(), []string{"wget"})
	if err != nil {
		t.Fatal(err)
	}

	if log := readLog(); log != "" {
		t.Fatalf("expected no escalation, got: %q", log)
	}
}

// UpdateCache escalation
// -----------------------------------------------------------------------------

func Test_UpdateCache_ReturnsNoEscalationErrorWhenNoTool(t *testing.T) {
	var tgt POSIXTarget
	tgt.Runner = tgt.RunCommand
	tgt.PkgBackend = &pkgmgr.Backend{
		Kind:           pkgmgr.Apt,
		UpdateCache:    "apt-get update -qq",
		IsUpgradable:   "apt list --upgradable %s",
		CacheNeedsRoot: true,
	}

	err := tgt.UpdateCache(t.Context())

	var noEsc target.NoEscalationError
	if !errors.As(err, &noEsc) {
		t.Fatalf("expected NoEscalationError, got %T: %v", err, err)
	}
	if noEsc.Op != "apt update-cache" {
		t.Fatalf("expected op %q, got %q", "apt update-cache", noEsc.Op)
	}
}

func Test_UpdateCache_UsesEscalationTool(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	tgt.PkgBackend = &pkgmgr.Backend{
		UpdateCache:    "echo update-cache",
		IsUpgradable:   "true %s",
		CacheNeedsRoot: true,
	}

	err := tgt.UpdateCache(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	cmd := readLog()
	if !strings.Contains(cmd, "echo update-cache") {
		t.Fatalf("expected escalated update-cache, got: %q", cmd)
	}
}

func Test_UpdateCache_NoEscalationWithoutCacheNeedsRoot(t *testing.T) {
	tgt, readLog := newCaptureTarget(t)
	tgt.PkgBackend = &pkgmgr.Backend{
		UpdateCache:    "echo update-cache",
		IsUpgradable:   "true %s",
		CacheNeedsRoot: false,
	}

	err := tgt.UpdateCache(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if log := readLog(); log != "" {
		t.Fatalf("expected no escalation, got: %q", log)
	}
}

func Test_UpdateCache_ErrorsWithoutUpgradeSupport(t *testing.T) {
	var tgt POSIXTarget
	tgt.Runner = tgt.RunCommand
	tgt.PkgBackend = &pkgmgr.Backend{
		Kind:        pkgmgr.Apt,
		IsInstalled: "dpkg -s %s",
		Install:     "apt-get install -y %s",
		Remove:      "apt-get remove -y %s",
	}

	err := tgt.UpdateCache(t.Context())
	if err == nil || !strings.Contains(err.Error(), "BUG") {
		t.Fatalf("expected BUG error, got: %v", err)
	}

	_, err = tgt.IsUpgradable(t.Context(), "foo")
	if err == nil || !strings.Contains(err.Error(), "BUG") {
		t.Fatalf("expected BUG error, got: %v", err)
	}
}

// newStagingTarget creates a POSIXTarget whose escalation tool preserves a
// copy of the staged file, mode included, so the test can inspect the file as
// the privileged copy saw it rather than after cleanup removed it.
func newStagingTarget(t *testing.T) (POSIXTarget, string) {
	t.Helper()
	dir := t.TempDir()
	kept := filepath.Join(dir, "kept")
	script := filepath.Join(dir, "escalate")

	// Invoked as: <script> cp <staged> <destination>
	err := os.WriteFile(script, []byte(
		"#!/bin/sh\ncp -p \"$2\" "+kept+"\n",
	), 0o755)
	if err != nil {
		t.Fatal(err)
	}

	tgt := POSIXTarget{Base: posix.Base{Escalate: script}}
	tgt.Runner = tgt.RunCommand
	return tgt, kept
}

// Test_EscalatedWriteFile_CreatesOwnerOnlyStagingFile pins issue #309: the
// staged file lived in world-readable /tmp at 0644 while holding whatever the
// step was writing, decrypted secrets included.
func Test_EscalatedWriteFile_CreatesOwnerOnlyStagingFile(t *testing.T) {
	tgt, kept := newStagingTarget(t)

	if err := tgt.escalatedWriteFile(t.Context(), "/etc/config", []byte("hunter2")); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(kept)
	if err != nil {
		t.Fatalf("escalation tool saw no staged file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("staged mode: got %04o, want 0600", got)
	}

	data, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hunter2" {
		t.Errorf("staged content: got %q, want %q", data, "hunter2")
	}
}

// Test_WriteStagedFile_RejectsExistingPath covers the O_EXCL half: scampi
// never writes into a path somebody else created, however it got there.
func Test_WriteStagedFile_RejectsExistingPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "squatted")
	if err := os.WriteFile(path, nil, 0o666); err != nil {
		t.Fatal(err)
	}

	err := writeStagedFile(path, []byte("hunter2"))
	if err == nil {
		t.Fatal("wrote into a pre-existing staging path")
	}
	if !errors.Is(err, os.ErrExist) {
		t.Errorf("error: got %v, want os.ErrExist", err)
	}

	data, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if len(data) != 0 {
		t.Errorf("secret leaked into the squatted file: %q", data)
	}
}

func Test_UpdateCache_ReturnsCacheUpdateError(t *testing.T) {
	tgt := newFailTarget(t)
	tgt.PkgBackend = &pkgmgr.Backend{
		UpdateCache:    "false",
		IsUpgradable:   "true %s",
		CacheNeedsRoot: false,
	}

	err := tgt.UpdateCache(t.Context())

	var cacheErr posix.CacheUpdateError
	if !errors.As(err, &cacheErr) {
		t.Fatalf("expected CacheUpdateError, got %T: %v", err, err)
	}
	if cacheErr.ExitCode != 1 {
		t.Fatalf("expected exit 1, got %d", cacheErr.ExitCode)
	}
}
