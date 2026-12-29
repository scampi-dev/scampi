// SPDX-License-Identifier: GPL-3.0-only

package spec

import (
	"testing"
)

func Test_RefResource_ReturnsStepIDName(t *testing.T) {
	got := RefResource(42)
	if got.Kind != ResourceRef {
		t.Errorf("RefResource(42).Kind = %v, want ResourceRef", got.Kind)
	}
	if got.Name != "42" {
		t.Errorf("RefResource(42).Name = %q, want %q", got.Name, "42")
	}
	if got := RefResource(0); got.Name != "0" {
		t.Errorf("RefResource(0).Name = %q, want %q", got.Name, "0")
	}
}
