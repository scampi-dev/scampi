// SPDX-License-Identifier: GPL-3.0-only

package spec

import (
	"strings"
	"testing"
)

func Test_ParseChecksum_ParsesAlgoAndHex(t *testing.T) {
	tests := []struct {
		in   string
		algo ChecksumAlgo
		hex  string
	}{
		{"sha256:abc123", AlgoSHA256, "abc123"},
		{"sha384:def", AlgoSHA384, "def"},
		{"sha512:0123", AlgoSHA512, "0123"},
		{"sha1:feed", AlgoSHA1, "feed"},
		{"md5:beef", AlgoMD5, "beef"},
		{"sha256:dead:beef", AlgoSHA256, "dead:beef"},
	}

	for _, tt := range tests {
		got, err := ParseChecksum(tt.in)
		if err != nil {
			t.Errorf("ParseChecksum(%q): %v", tt.in, err)
			continue
		}
		if got.Algo != tt.algo || got.Hex != tt.hex {
			t.Errorf("ParseChecksum(%q) = %+v, want algo=%v hex=%q", tt.in, got, tt.algo, tt.hex)
		}
		if got.String() != tt.in {
			t.Errorf("ParseChecksum(%q).String() = %q, want round-trip", tt.in, got.String())
		}
	}
}

func Test_ParseChecksum_RejectsMalformedInput(t *testing.T) {
	tests := []struct {
		in      string
		wantSub string
	}{
		{"", "algo:hex"},
		{"sha256", "algo:hex"},
		{"sha256:", "algo:hex"},
		{":abc123", "unsupported algorithm"},
		{"crc32:abc123", "unsupported algorithm \"crc32\""},
		{"SHA256:abc123", "unsupported algorithm \"SHA256\""},
	}

	for _, tt := range tests {
		got, err := ParseChecksum(tt.in)
		if err == nil {
			t.Errorf("ParseChecksum(%q) = %+v, want error", tt.in, got)
			continue
		}
		// Parse failures are the bare string error type, not wrapped.
		if !strings.Contains(err.Error(), tt.wantSub) {
			t.Errorf("ParseChecksum(%q) error = %q, want substring %q", tt.in, err, tt.wantSub)
		}
		if got != (Checksum{}) {
			t.Errorf("ParseChecksum(%q) = %+v on error, want zero", tt.in, got)
		}
	}
}

func Test_ChecksumAlgo_ReturnsName(t *testing.T) {
	tests := []struct {
		algo ChecksumAlgo
		want string
	}{
		{AlgoSHA256, "sha256"},
		{AlgoSHA384, "sha384"},
		{AlgoSHA512, "sha512"},
		{AlgoSHA1, "sha1"},
		{AlgoMD5, "md5"},
		{ChecksumAlgo(0), "unknown"},
		{ChecksumAlgo(99), "unknown"},
	}

	for _, tt := range tests {
		if got := tt.algo.String(); got != tt.want {
			t.Errorf("ChecksumAlgo(%d).String() = %q, want %q", tt.algo, got, tt.want)
		}
	}
}

func Test_Checksum_IsZeroMatchesUnsetAlgo(t *testing.T) {
	if !(Checksum{}).IsZero() {
		t.Error("zero Checksum should report IsZero")
	}
	if (Checksum{Algo: AlgoSHA256, Hex: "abc"}).IsZero() {
		t.Error("parsed Checksum should not report IsZero")
	}
	if !(Checksum{Hex: "abc"}).IsZero() {
		t.Error("Checksum with hex but no algo should still report IsZero (algo==0 check)")
	}
}
