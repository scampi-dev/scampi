// SPDX-License-Identifier: GPL-3.0-only

package secret

import "testing"

func Test_Redactor_RedactsKnownValue(t *testing.T) {
	r := NewRedactor()
	r.Add("test-fixture-secret-not-real")

	got := r.Redact("samba-tool ... --adminpass='test-fixture-secret-not-real'")
	want := "samba-tool ... --adminpass='" + DefaultMask + "'"
	if got != want {
		t.Errorf("Redact = %q, want %q", got, want)
	}
}

func Test_Redactor_RedactsMultipleOccurrences(t *testing.T) {
	r := NewRedactor()
	r.Add("hunter2")

	got := r.Redact("first: hunter2 / second: hunter2 / third: hunter2")
	for i, ch := range got {
		_ = i
		_ = ch
	}
	if !contains(got, DefaultMask) || contains(got, "hunter2") {
		t.Errorf("Redact = %q, expected all hunter2 replaced", got)
	}
}

func Test_Redactor_RedactsMultipleSecrets(t *testing.T) {
	r := NewRedactor()
	r.Add("admin-password-1234")
	r.Add("api-key-abcdefgh")

	got := r.Redact("user=admin pass=admin-password-1234 token=api-key-abcdefgh")
	if contains(got, "admin-password-1234") || contains(got, "api-key-abcdefgh") {
		t.Errorf("Redact failed to remove both: %q", got)
	}
}

func Test_Redactor_IgnoresShortSecrets(t *testing.T) {
	r := NewRedactor()
	// 3-char secrets are too short - substring redaction would
	// false-positive on legitimate text containing the same chars.
	// The threshold is conservative; users with truly short secrets
	// have a worse problem than redaction failing.
	r.Add("abc")

	got := r.Redact("abcdef should not be redacted")
	if !contains(got, "abcdef") {
		t.Errorf("Redact dropped legitimate text containing short secret: %q", got)
	}
}

func Test_Redactor_IgnoresEmptyValues(t *testing.T) {
	r := NewRedactor()
	r.Add("")
	if got := r.Redact("anything"); got != "anything" {
		t.Errorf("Redact mangled output for empty-secret input: %q", got)
	}
}

func Test_Redactor_TreatsNilReceiverAsNoop(t *testing.T) {
	// A nil redactor is a no-op - useful for code paths that may not
	// have wiring in place yet (LSP, tests).
	var r *Redactor
	if got := r.Redact("plain text"); got != "plain text" {
		t.Errorf("nil redactor changed output: %q", got)
	}
	r.Add("ignored") // must not panic
}

// Output is redacted per rendered line, so a secret stored with a trailing
// newline - what `echo v | scampi secrets set` produces - never appears in a
// line as the exact stored bytes. Whole-string matching missed it entirely
// and printed the secret in clear.
func Test_Redactor_RedactsTrailingNewlineSecrets(t *testing.T) {
	r := NewRedactor()
	r.Add("hunter2secret\n")

	got := r.Redact("sh: check-hunter2secret: command not found")
	if contains(got, "hunter2secret") {
		t.Errorf("secret survived redaction: %q", got)
	}
	if !contains(got, DefaultMask) {
		t.Errorf("expected the mask in output, got %q", got)
	}
}

func Test_Redactor_RedactsMultilineSecrets(t *testing.T) {
	r := NewRedactor()
	r.Add("-----BEGIN KEY-----\nabcd1234\n-----END KEY-----\n")

	// The renderer hands over one line at a time.
	got := r.Redact("key material: abcd1234")
	if contains(got, "abcd1234") {
		t.Errorf("secret line survived redaction: %q", got)
	}
}

// Splitting into lines must not lower the length threshold: a long secret
// containing a short line would otherwise register that line and shred
// legitimate output.
func Test_Redactor_IgnoresShortLinesOfLongSecrets(t *testing.T) {
	r := NewRedactor()
	r.Add("abc\nlongenoughsecret")

	got := r.Redact("abcdef should survive")
	if !contains(got, "abcdef") {
		t.Errorf("short line of a multi-line secret shredded output: %q", got)
	}
}

func Test_Redactor_DedupsRepeatedAdds(t *testing.T) {
	r := NewRedactor()
	r.Add("password1234")
	r.Add("password1234")
	r.Add("password1234")
	if n := r.Size(); n != 1 {
		t.Errorf("Size = %d after duplicate Adds, want 1", n)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
