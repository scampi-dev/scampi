// SPDX-License-Identifier: GPL-3.0-only

package spec

import (
	"testing"
)

func Test_SourceRef_DisplayPathMatchesKind(t *testing.T) {
	tests := []struct {
		name string
		ref  SourceRef
		want string
	}{
		{"inline", SourceRef{Kind: SourceInline, Content: "hi"}, "(inline)"},
		{"remote", SourceRef{Kind: SourceURL, URL: "https://example.com/f.tgz"}, "https://example.com/f.tgz"},
		{"target", SourceRef{Kind: SourceTargetFile, Path: "/etc/app.conf"}, "(target:/etc/app.conf)"},
		{"local", SourceRef{Kind: SourceFile, Path: "/tmp/src.txt"}, "/tmp/src.txt"},
		{"unknown kind falls through to path", SourceRef{Kind: SourceRefKind(99), Path: "/tmp/x"}, "/tmp/x"},
	}

	for _, tt := range tests {
		if got := tt.ref.DisplayPath(); got != tt.want {
			t.Errorf("%s: DisplayPath = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func Test_SourceRef_NeedsResolutionOnlyForRemote(t *testing.T) {
	tests := []struct {
		kind SourceRefKind
		want bool
	}{
		{SourceFile, false},
		{SourceInline, false},
		{SourceURL, true},
		{SourceTargetFile, false},
	}

	for _, tt := range tests {
		if got := (SourceRef{Kind: tt.kind}).NeedsResolution(); got != tt.want {
			t.Errorf("kind %d: NeedsResolution = %v, want %v", tt.kind, got, tt.want)
		}
	}
}

func Test_SourceRef_IsZeroMatchesEmptyRef(t *testing.T) {
	if !(SourceRef{}).IsZero() {
		t.Error("empty SourceRef should report IsZero")
	}
	filled := []SourceRef{
		{Path: "/tmp/x"},
		{Content: "hi"},
		{URL: "https://example.com/f"},
	}
	for _, ref := range filled {
		if ref.IsZero() {
			t.Errorf("SourceRef %+v should not report IsZero", ref)
		}
	}
}
