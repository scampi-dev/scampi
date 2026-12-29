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

func setupSecretsEnv(t *testing.T) (secretsFile string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("SCAMPI_AGE_KEY", "")
	t.Setenv("SCAMPI_AGE_KEY_FILE", "")
	t.Setenv("SCAMPI_SECRETS_FILE", "")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "init")
	if code != 0 {
		t.Fatalf("secrets init exit = %d (err=%v), want 0", code, err)
	}
	return filepath.Join(dir, "secrets.age.json")
}

func setSecret(t *testing.T, file, key, value string) {
	t.Helper()
	_, _, code, err := runRoot(t, "--ascii", "secrets", "set", "--file", file, key, value)
	if code != 0 {
		t.Fatalf("secrets set %s exit = %d (err=%v), want 0", key, code, err)
	}
}

func Test_SecretsInit_CreatesKeyFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("SCAMPI_AGE_KEY", "")
	t.Setenv("SCAMPI_AGE_KEY_FILE", "")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "init")
	if code != 0 {
		t.Fatalf("secrets init exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	keyPath := filepath.Join(dir, "config", "scampi", "age.key")
	info, serr := os.Stat(keyPath)
	if serr != nil {
		t.Fatalf("key file %s: %v", keyPath, serr)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode = %v, want 0600", info.Mode().Perm())
	}
	if !strings.Contains(out, "age1") {
		t.Errorf("secrets init should print the recipient, got:\n%s", out)
	}
}

func Test_SecretsInit_RejectsExistingKey(t *testing.T) {
	setupSecretsEnv(t)

	_, _, code, err := runRoot(t, "--ascii", "secrets", "init")
	if code != 1 {
		t.Errorf("second secrets init exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("second secrets init error = %v, want already-exists notice", err)
	}
}

func Test_SecretsSet_SetsEncryptedValue(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "s3cr3t-value")

	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cr3t-value") {
		t.Errorf("store file leaks plaintext: %s", raw)
	}
	if !strings.Contains(string(raw), "AGE[") {
		t.Errorf("store file should hold an AGE[...] value, got: %s", raw)
	}
}

func Test_SecretsSet_RejectsEmptyValue(t *testing.T) {
	file := setupSecretsEnv(t)

	_, _, code, _ := runRoot(t, "--ascii", "secrets", "set", "--file", file, "api_key", "")
	if code != 1 {
		t.Errorf("secrets set with empty value exit = %d, want 1", code)
	}
}

func Test_SecretsGet_ReturnsStoredValue(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "s3cr3t-value")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "get", "--file", file, "api_key")
	if code != 0 {
		t.Fatalf("secrets get exit = %d (err=%v), want 0", code, err)
	}
	if out != "s3cr3t-value" {
		t.Errorf("secrets get = %q, want %q", out, "s3cr3t-value")
	}
}

func Test_SecretsGet_ReportsMissingKey(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "present", "v")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "get", "--file", file, "absent")
	if code != 1 {
		t.Errorf("secrets get absent key exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("secrets get error = %v, want not-found notice", err)
	}
}

func Test_SecretsList_ShowsSortedKeys(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "zeta", "1")
	setSecret(t, file, "alpha", "2")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "list", "--file", file)
	if code != 0 {
		t.Fatalf("secrets list exit = %d (err=%v), want 0", code, err)
	}
	if !strings.Contains(out, "alpha") || !strings.Contains(out, "zeta") {
		t.Errorf("secrets list missing keys, got:\n%s", out)
	}
	if strings.Index(out, "alpha") > strings.Index(out, "zeta") {
		t.Errorf("secrets list not sorted, got:\n%s", out)
	}
}

func Test_SecretsInfo_CountsRecipients(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "v")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "info", "--file", file)
	if code != 0 {
		t.Fatalf("secrets info exit = %d (err=%v), want 0", code, err)
	}
	if !strings.Contains(out, "api_key") || !strings.Contains(out, "1 recipient(s)") {
		t.Errorf("secrets info = %q, want key with 1 recipient", out)
	}
}

func Test_SecretsPubkey_ShowsPublicKey(t *testing.T) {
	setupSecretsEnv(t)

	out, _, code, err := runRoot(t, "--ascii", "secrets", "pubkey")
	if code != 0 {
		t.Fatalf("secrets pubkey exit = %d (err=%v), want 0", code, err)
	}
	if !strings.HasPrefix(strings.TrimSpace(out), "age1") {
		t.Errorf("secrets pubkey = %q, want age1... recipient", out)
	}
}

func Test_SecretsDel_RemovesKey(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "v")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "del", "--file", file, "api_key")
	if code != 0 {
		t.Fatalf("secrets del exit = %d (err=%v), want 0", code, err)
	}

	out, _, code, _ := runRoot(t, "--ascii", "secrets", "list", "--file", file)
	if code != 0 {
		t.Fatalf("secrets list after del exit = %d, want 0", code)
	}
	if strings.Contains(out, "api_key") {
		t.Errorf("deleted key still listed, got:\n%s", out)
	}
}

func Test_SecretsDel_ReportsMissingKey(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "present", "v")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "del", "--file", file, "absent")
	if code != 1 {
		t.Errorf("secrets del absent key exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("secrets del error = %v, want not-found notice", err)
	}
}

func Test_SecretsList_ReportsMissingFile(t *testing.T) {
	setupSecretsEnv(t)
	// No --file, no $SCAMPI_SECRETS_FILE (cleared by setup) and no
	// discoverable store in an empty working directory.
	t.Chdir(t.TempDir())

	_, _, code, err := runRoot(t, "--ascii", "secrets", "list")
	if code != 1 {
		t.Errorf("secrets list without a store exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "no secrets file") {
		t.Errorf("secrets list error = %v, want no-secrets-file hint", err)
	}
}

func Test_SecretsRecrypt_RespectsExplicitRecipient(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "s3cr3t-value")

	pubOut, _, code, err := runRoot(t, "--ascii", "secrets", "pubkey")
	if code != 0 {
		t.Fatalf("secrets pubkey exit = %d (err=%v), want 0", code, err)
	}
	pub := strings.TrimSpace(pubOut)

	_, _, code, err = runRoot(t, "--ascii", "secrets", "recrypt", "--file", file, "--recipient", pub)
	if code != 0 {
		t.Fatalf("secrets recrypt exit = %d (err=%v), want 0", code, err)
	}

	out, _, code, err := runRoot(t, "--ascii", "secrets", "get", "--file", file, "api_key")
	if code != 0 {
		t.Fatalf("secrets get after recrypt exit = %d (err=%v), want 0", code, err)
	}
	if out != "s3cr3t-value" {
		t.Errorf("value after recrypt = %q, want %q", out, "s3cr3t-value")
	}
}

func Test_CountRecipients_ReturnsZeroForPlaintext(t *testing.T) {
	if got := countRecipients("not-encrypted"); got != 0 {
		t.Errorf("countRecipients(plaintext) = %d, want 0", got)
	}
	if got := countRecipients("AGE[!!!not-base64!!!]"); got != 0 {
		t.Errorf("countRecipients(garbage) = %d, want 0", got)
	}
}

func Test_SortedKeys_SortsMapKeys(t *testing.T) {
	got := sortedKeys(map[string]string{"zeta": "1", "alpha": "2", "mid": "3"})
	want := []string{"alpha", "mid", "zeta"}
	if len(got) != len(want) {
		t.Fatalf("sortedKeys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sortedKeys[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := sortedKeys(map[string]string{}); len(got) != 0 {
		t.Errorf("sortedKeys(empty) = %v, want empty", got)
	}
}

func Test_Store_ReturnsWrittenEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")

	if err := writeStore(path, map[string]string{"k": "v"}); err != nil {
		t.Fatalf("writeStore: %v", err)
	}
	got, err := readStore(path)
	if err != nil {
		t.Fatalf("readStore: %v", err)
	}
	if got["k"] != "v" {
		t.Errorf("readStore = %v, want k=v", got)
	}

	if _, err := readStore(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("readStore(missing): want error, got nil")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readStore(bad); err == nil {
		t.Error("readStore(invalid json): want error, got nil")
	}
}
