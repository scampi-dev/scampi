// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"strings"
	"testing"
)

func Test_CaretPadding_MirrorsSourceWhitespace(t *testing.T) {
	tests := []struct {
		name string
		line string
		col  int
		want string
	}{
		{
			name: "col zero",
			line: "hello",
			col:  0,
			want: "",
		},
		{
			name: "col one",
			line: "hello",
			col:  1,
			want: "",
		},
		{
			name: "spaces only",
			line: "hello world",
			col:  7,
			want: "      ",
		},
		{
			name: "tab preserved",
			line: "\thello",
			col:  3,
			want: "\t ",
		},
		{
			name: "multiple tabs",
			line: "\t\thello",
			col:  4,
			want: "\t\t ",
		},
		{
			name: "col beyond text length",
			line: "hi",
			col:  10,
			want: "  ",
		},
		{
			name: "mixed tabs and spaces",
			line: "  \thello",
			col:  5,
			want: "  \t ",
		},
		{
			name: "empty line col 1",
			line: "",
			col:  1,
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := caretPadding(tt.line, tt.col)
			if got != tt.want {
				t.Errorf("caretPadding(%q, %d) = %q, want %q", tt.line, tt.col, got, tt.want)
			}
		})
	}
}

// The line-number gutter wrote the color constant with a raw %s, bypassing
// the useColor gate, so piped output and --color=never both carried literal
// escape bytes.
func Test_RenderSnippetBody_OmitsAnsiWhenColorDisabled(t *testing.T) {
	f := newFormatter(fancyGlyphs, false, nil, nil)

	var b strings.Builder
	f.renderSnippetBody(&b, snippet{
		filename: "config.scampi",
		line:     9,
		startCol: 16,
		endCol:   28,
		text:     `let resolver = secrets.from_age(path = "secrets.age.json")`,
		ok:       true,
	})

	if got := b.String(); strings.Contains(got, "\x1b") {
		t.Errorf("escape bytes in uncolored snippet: %q", got)
	}
}

// With color on, the gutter must still be colored: the fix must not silently
// drop the styling it was meant to apply.
func Test_RenderSnippetBody_KeepsAnsiWhenColorEnabled(t *testing.T) {
	f := newFormatter(fancyGlyphs, true, nil, nil)

	var b strings.Builder
	f.renderSnippetBody(&b, snippet{
		filename: "config.scampi",
		line:     9,
		startCol: 1,
		endCol:   4,
		text:     "let x = 1",
		ok:       true,
	})

	if got := b.String(); !strings.Contains(got, "\x1b") {
		t.Errorf("gutter not colored with color on: %q", got)
	}
}

// A wide rune occupies two terminal cells, so one space per rune lands the
// caret short by one cell for every wide rune before the target column.
func Test_CaretPadding_AlignsWideRunes(t *testing.T) {
	tests := []struct {
		name string
		line string
		col  int
		want int // expected padding width in cells
	}{
		// Non-ASCII as escapes: Go source here is ASCII-only.
		{"ascii only", "abcdef", 4, 3},
		{"cjk prefix", "\u6f22\u5b57x", 3, 4},
		{"cjk then ascii", "\u6f22ab", 3, 3},
		{"emoji prefix", "\U0001f600x", 2, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := caretPadding(tt.line, tt.col)
			if len(got) != tt.want {
				t.Errorf("padding width: got %d (%q), want %d", len(got), got, tt.want)
			}
		})
	}
}

func Test_UnderlineRange_MatchesSpanWidth(t *testing.T) {
	tests := []struct {
		name  string
		start int
		end   int
		want  string
	}{
		{
			name:  "end less than start",
			start: 5,
			end:   3,
			want:  "^",
		},
		{
			name:  "end equals start",
			start: 5,
			end:   5,
			want:  "^",
		},
		{
			name:  "single char span",
			start: 5,
			end:   6,
			want:  "~",
		},
		{
			name:  "multi char span",
			start: 1,
			end:   5,
			want:  "~~~~",
		},
		{
			name:  "wide span",
			start: 0,
			end:   10,
			want:  "~~~~~~~~~~",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := underlineRange(tt.start, tt.end)
			if got != tt.want {
				t.Errorf("underlineRange(%d, %d) = %q, want %q", tt.start, tt.end, got, tt.want)
			}
		})
	}
}
