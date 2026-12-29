// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"strings"
	"testing"
)

func Test_Version_ShowsVersionNumber(t *testing.T) {
	out, _, code, err := runRoot(t, "version")
	if code != 0 {
		t.Fatalf("version exit = %d (err=%v), want 0", code, err)
	}
	if !strings.Contains(out, "scampi "+version) {
		t.Errorf("version output = %q, want %q", out, "scampi "+version)
	}
}

func Test_Legend_ShowsReferenceCard(t *testing.T) {
	out, _, code, err := runRoot(t, "--ascii", "legend")
	if code != 0 {
		t.Fatalf("legend exit = %d (err=%v), want 0", code, err)
	}
	for _, want := range []string{"change", "error", "plan"} {
		if !strings.Contains(out, want) {
			t.Errorf("legend output missing %q, got:\n%s", want, out)
		}
	}
}
