// SPDX-License-Identifier: GPL-3.0-only

package layout

import (
	"testing"
)

func Test_WrapText_WrapsAtWordBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		maxLen int
		want   []string
	}{
		{
			name:   "fits in one line",
			text:   "hello world",
			maxLen: 20,
			want:   []string{"hello world"},
		},
		{
			name:   "exact fit",
			text:   "hello world",
			maxLen: 11,
			want:   []string{"hello world"},
		},
		{
			name:   "wraps at word boundary",
			text:   "hello world",
			maxLen: 8,
			want:   []string{"hello", "world"},
		},
		{
			name:   "multiple wraps",
			text:   "one two three four five",
			maxLen: 10,
			want:   []string{"one two", "three four", "five"},
		},
		{
			name:   "long word exceeds max",
			text:   "supercalifragilistic",
			maxLen: 10,
			want:   []string{"supercalifragilistic"},
		},
		{
			name:   "empty string",
			text:   "",
			maxLen: 10,
			want:   []string{""},
		},
		{
			name:   "zero maxLen returns as-is",
			text:   "hello world",
			maxLen: 0,
			want:   []string{"hello world"},
		},
		{
			name:   "single word",
			text:   "hello",
			maxLen: 3,
			want:   []string{"hello"},
		},
		{
			name:   "multiple spaces preserved when fits",
			text:   "hello   world",
			maxLen: 20,
			want:   []string{"hello   world"},
		},
		{
			name:   "multiple spaces collapsed on wrap",
			text:   "hello   world   foo",
			maxLen: 12,
			want:   []string{"hello world", "foo"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WrapText(tt.text, tt.maxLen)
			if len(got) != len(tt.want) {
				t.Fatalf("WrapText(%q, %d) = %v, want %v", tt.text, tt.maxLen, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("line %d = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func Test_VisibleLen_IgnoresANSI(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"plain", 5},
		{"\x1b[31mred\x1b[0m", 3},
		{"\x1b[1;32mbold green\x1b[0m!", 11},
	}
	for _, tt := range tests {
		if got := VisibleLen(tt.in); got != tt.want {
			t.Errorf("VisibleLen(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func Test_FitLine_TrimsToMaxLen(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		maxLen   int
		ellipsis string
		want     string
	}{
		{"fits untouched", "short", 10, "...", "short"},
		{"exact fit untouched", "exactly10!", 10, "...", "exactly10!"},
		{"truncates with ellipsis", "hello world", 8, "...", "hello..."},
		{"single char ellipsis", "hello world", 5, "\u2026", "hell\u2026"},
		{"zero maxLen returns as-is", "hello world", 0, "...", "hello world"},
		{"negative maxLen returns as-is", "hello world", -3, "...", "hello world"},
	}
	for _, tt := range tests {
		if got := FitLine(tt.in, tt.maxLen, tt.ellipsis); got != tt.want {
			t.Errorf("%s: FitLine(%q, %d, %q) = %q, want %q",
				tt.name, tt.in, tt.maxLen, tt.ellipsis, got, tt.want)
		}
	}
}

func Test_FitLine_PreservesANSI(t *testing.T) {
	// Color codes must survive truncation and must not count toward
	// the width budget, or colored lines elide at the wrong point.
	in := "\x1b[31mhello world\x1b[0m"
	got := FitLine(in, 8, "...")
	want := "\x1b[31mhello\x1b[31m..."
	if got != want {
		t.Errorf("FitLine(colored) = %q, want %q", got, want)
	}
	if VisibleLen(got) != 8 {
		t.Errorf("VisibleLen(FitLine(colored)) = %d, want 8", VisibleLen(got))
	}
}

func Test_FitLine_ReturnsEllipsisWhenNarrowerThanEllipsis(t *testing.T) {
	if got := FitLine("hello world", 2, "..."); got != "..." {
		t.Errorf("FitLine(maxLen<ellipsis) = %q, want %q", got, "...")
	}
	if got := FitLine("hello world", 3, "..."); got != "..." {
		t.Errorf("FitLine(maxLen==ellipsis) = %q, want %q", got, "...")
	}
}

func Test_Plural_ReturnsSuffixForNonSingular(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "s"},
		{1, ""},
		{2, "s"},
		{-1, "s"},
	}
	for _, tt := range tests {
		if got := Plural(tt.n); got != tt.want {
			t.Errorf("Plural(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}
