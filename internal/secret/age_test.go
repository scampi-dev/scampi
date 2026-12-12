// SPDX-License-Identifier: GPL-3.0-only

package secret

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"testing"

	"filippo.io/age"
)

func generateTestKeypair(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatalf("generating keypair: %v", err)
	}
	return id
}

// legacyTestKey is a throwaway pre-quantum key, hardcoded rather than
// generated so the compatibility test does not call the deprecated
// GenerateX25519Identity. It guards nothing real.
const legacyTestKey = "AGE-SECRET-KEY-18C7V4V3FQM65070MACEUSXY99Z3Z2HCS9AVFKNMFD8QK70PUNSFS2UM8XG"

func legacyTestKeypair(t *testing.T) *age.X25519Identity {
	t.Helper()
	id, err := age.ParseX25519Identity(legacyTestKey)
	if err != nil {
		t.Fatalf("parsing legacy key: %v", err)
	}
	return id
}

// Encrypt/Decrypt round-trip
// -----------------------------------------------------------------------------

func Test_Age_RoundTripsPlaintext(t *testing.T) {
	id := generateTestKeypair(t)
	plaintext := "hunter2"

	encrypted, err := EncryptValue(plaintext, []age.Recipient{id.Recipient()})
	if err != nil {
		t.Fatalf("EncryptValue: %v", err)
	}

	if !IsAgeEncrypted(encrypted) {
		t.Fatalf("encrypted value should have AGE[...] wrapper, got %q", encrypted)
	}

	decrypted, err := DecryptValue(encrypted, []age.Identity{id})
	if err != nil {
		t.Fatalf("DecryptValue: %v", err)
	}

	if decrypted != plaintext {
		t.Errorf("round-trip mismatch: got %q, want %q", decrypted, plaintext)
	}
}

func Test_Age_DecryptsPreQuantumValues(t *testing.T) {
	id := legacyTestKeypair(t)
	plaintext := "hunter2"

	encrypted, err := EncryptValue(plaintext, []age.Recipient{id.Recipient()})
	if err != nil {
		t.Fatalf("EncryptValue: %v", err)
	}

	decrypted, err := DecryptValue(encrypted, []age.Identity{id})
	if err != nil {
		t.Fatalf("DecryptValue: %v", err)
	}

	if decrypted != plaintext {
		t.Errorf("round-trip mismatch: got %q, want %q", decrypted, plaintext)
	}
}

// IsAgeEncrypted
// -----------------------------------------------------------------------------

func Test_IsAgeEncrypted_DetectsWrapper(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"AGE[abc123]", true},
		{"AGE[]", true},
		{"plaintext", false},
		{"AGE[incomplete", false},
		{"incomplete]", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := IsAgeEncrypted(tt.input); got != tt.want {
			t.Errorf("IsAgeEncrypted(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

// NewAgeBackend
// -----------------------------------------------------------------------------

func Test_AgeBackend_DecryptsStoredValues(t *testing.T) {
	id := generateTestKeypair(t)

	enc1, err := EncryptValue("hunter2", []age.Recipient{id.Recipient()})
	if err != nil {
		t.Fatal(err)
	}
	enc2, err := EncryptValue("tok-abc", []age.Recipient{id.Recipient()})
	if err != nil {
		t.Fatal(err)
	}

	data, _ := json.Marshal(map[string]string{
		"db_pass":   enc1,
		"api_token": enc2,
	})

	b, err := NewAgeBackend(data, []age.Identity{id})
	if err != nil {
		t.Fatalf("NewAgeBackend: %v", err)
	}

	if b.Name() != "age" {
		t.Errorf("Name: got %q, want %q", b.Name(), "age")
	}

	val, ok, err := b.Lookup("db_pass")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if !ok {
		t.Fatal("Lookup(db_pass): not found")
	}
	if val != "hunter2" {
		t.Errorf("Lookup(db_pass): got %q, want %q", val, "hunter2")
	}

	_, ok, _ = b.Lookup("missing")
	if ok {
		t.Error("Lookup(missing): should not be found")
	}
}

func Test_AgeBackend_RejectsInvalidBase64(t *testing.T) {
	data, _ := json.Marshal(map[string]string{
		"key": "AGE[not-valid-base64!!!]",
	})

	id := generateTestKeypair(t)
	_, err := NewAgeBackend(data, []age.Identity{id})
	if err == nil {
		t.Fatal("expected error for invalid base64")
	}
}

func Test_AgeBackend_RejectsWrongIdentity(t *testing.T) {
	encryptor := generateTestKeypair(t)
	wrongKey := generateTestKeypair(t)

	enc, err := EncryptValue("secret", []age.Recipient{encryptor.Recipient()})
	if err != nil {
		t.Fatal(err)
	}

	data, _ := json.Marshal(map[string]string{"key": enc})

	_, err = NewAgeBackend(data, []age.Identity{wrongKey})
	if err == nil {
		t.Fatal("expected error for wrong identity")
	}
}

func Test_AgeBackend_RejectsInvalidJSON(t *testing.T) {
	id := generateTestKeypair(t)
	_, err := NewAgeBackend([]byte(`not json`), []age.Identity{id})
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// ResolveIdentities
// -----------------------------------------------------------------------------

func Test_ResolveIdentities_HonorsEnvKey(t *testing.T) {
	id := generateTestKeypair(t)

	lookup := func(key string) (string, bool) {
		if key == envAgeKey {
			return id.String(), true
		}
		return "", false
	}
	readFile := func(string) ([]byte, error) {
		return nil, fmt.Errorf("should not be called")
	}

	ids, err := ResolveIdentities(lookup, readFile)
	if err != nil {
		t.Fatalf("ResolveIdentities: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("expected 1 identity, got %d", len(ids))
	}
}

func Test_ResolveIdentities_HonorsEnvKeyFile(t *testing.T) {
	id := generateTestKeypair(t)

	lookup := func(key string) (string, bool) {
		if key == envAgeKeyFile {
			return "/tmp/test.key", true
		}
		return "", false
	}
	readFile := func(path string) ([]byte, error) {
		if path == "/tmp/test.key" {
			return []byte(id.String()), nil
		}
		return nil, fs.ErrNotExist
	}

	ids, err := ResolveIdentities(lookup, readFile)
	if err != nil {
		t.Fatalf("ResolveIdentities: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("expected 1 identity, got %d", len(ids))
	}
}

func Test_ResolveIdentities_FallsBackToDefaultFile(t *testing.T) {
	id := generateTestKeypair(t)
	expectedPath := "/fake/home/.config/scampi/age.key"

	lookup := func(key string) (string, bool) {
		if key == "HOME" {
			return "/fake/home", true
		}
		return "", false
	}
	readFile := func(path string) ([]byte, error) {
		if path == expectedPath {
			return []byte(id.String()), nil
		}
		return nil, fs.ErrNotExist
	}

	ids, err := ResolveIdentities(lookup, readFile)
	if err != nil {
		t.Fatalf("ResolveIdentities: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("expected 1 identity, got %d", len(ids))
	}
}

func Test_ResolveIdentities_ErrorsWhenNothingAvailable(t *testing.T) {
	lookup := func(string) (string, bool) {
		return "", false
	}
	readFile := func(string) ([]byte, error) {
		return nil, fs.ErrNotExist
	}

	_, err := ResolveIdentities(lookup, readFile)
	if err == nil {
		t.Fatal("expected error when no identity is available")
	}
}
