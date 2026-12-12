// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Store writes
// -----------------------------------------------------------------------------

func Test_WriteStore_RewritesStoreContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secrets.age.json")

	if err := writeStore(path, map[string]string{"a": "AGE[one]"}); err != nil {
		t.Fatalf("writeStore: %v", err)
	}
	if err := writeStore(path, map[string]string{"b": "AGE[two]"}); err != nil {
		t.Fatalf("writeStore rewrite: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	var store map[string]string
	if err := json.Unmarshal(data, &store); err != nil {
		t.Fatalf("store is not valid JSON after rewrite: %v", err)
	}
	if store["b"] != "AGE[two]" {
		t.Errorf("store content: got %+v", store)
	}
	if _, stale := store["a"]; stale {
		t.Errorf("rewrite left the previous key behind: %+v", store)
	}
}

// writeStore renames a temp file over the target, which carries the temp
// file's mode with it. A store deliberately shared with other recipients
// must not silently become private.
func Test_WriteStore_PreservesExistingMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secrets.age.json")

	if err := os.WriteFile(path, []byte("{}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := writeStore(path, map[string]string{"a": "AGE[one]"}); err != nil {
		t.Fatalf("writeStore: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Errorf("mode: got %o, want %o", got, 0o640)
	}
}

func Test_WriteStore_CreatesNewStorePrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secrets.age.json")

	if err := writeStore(path, map[string]string{"a": "AGE[one]"}); err != nil {
		t.Fatalf("writeStore: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode for a new store: got %o, want %o", got, 0o600)
	}
}

func Test_WriteStore_LeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secrets.age.json")

	if err := writeStore(path, map[string]string{"a": "AGE[one]"}); err != nil {
		t.Fatalf("writeStore: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "secrets.age.json" {
			t.Errorf("writeStore left %q behind", e.Name())
		}
	}
}

// Plaintext store guard
// -----------------------------------------------------------------------------

// Discovery returns secrets.file.json when it is the only store present, and
// the write commands always encrypt. Without this guard a from_file user ends
// up with an AGE[...] blob as the stored value, and the next apply configures
// the real system with that literal string.
func Test_RefuseWriteToPlaintextStore_RejectsFromFileStore(t *testing.T) {
	err := refuseWriteToPlaintextStore("secrets.file.json")
	if err == nil {
		t.Fatal("expected a refusal for the plaintext store")
	}
	if !strings.Contains(err.Error(), "plaintext store") {
		t.Errorf("error should explain why, got %v", err)
	}
	if !strings.Contains(err.Error(), "secrets.age.json") {
		t.Errorf("error should name the alternative, got %v", err)
	}
}

func Test_RefuseWriteToPlaintextStore_RejectsNestedPath(t *testing.T) {
	if err := refuseWriteToPlaintextStore("conf/env/secrets.file.json"); err == nil {
		t.Error("the guard must match on the base name, not the whole path")
	}
}

func Test_RefuseWriteToPlaintextStore_AllowsAgeStore(t *testing.T) {
	if err := refuseWriteToPlaintextStore("secrets.age.json"); err != nil {
		t.Errorf("age store must be writable: %v", err)
	}
	if err := refuseWriteToPlaintextStore("custom.json"); err != nil {
		t.Errorf("a custom store must be writable: %v", err)
	}
}
