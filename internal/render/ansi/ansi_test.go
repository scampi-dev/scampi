// SPDX-License-Identifier: GPL-3.0-only

package ansi

import (
	"testing"
)

func Test_ANSI_ReturnsEmptyStringWhenPlain(t *testing.T) {
	if got := (ANSI{}).String(); got != "" {
		t.Errorf("ANSI{}.String() = %q, want empty", got)
	}
	if got := (ANSI{}).Wrap("x"); got != "x"+Reset {
		t.Errorf("ANSI{}.Wrap(%q) = %q, want %q", "x", got, "x"+Reset)
	}
}

func Test_ANSI_DedupesRepeatedParams(t *testing.T) {
	got := Red().Bold().Bold().BgRed().BgRed().String()
	want := "\x1b[31;1;41m"
	if got != want {
		t.Errorf("repeated params = %q, want %q", got, want)
	}
}

func Test_Wrap_WrapsTextWithReset(t *testing.T) {
	got := Green().Bold().Wrap("ok")
	want := "\x1b[32;1mok" + Reset
	if got != want {
		t.Errorf("Wrap = %q, want %q", got, want)
	}
}

func Test_CursorUp_ReturnsEmptyForNonPositive(t *testing.T) {
	for _, n := range []int{0, -1, -42} {
		if got := CursorUp(n); got != "" {
			t.Errorf("CursorUp(%d) = %q, want empty", n, got)
		}
	}
}

func Test_CursorUp_ReturnsEscapeForPositive(t *testing.T) {
	if got := CursorUp(3); got != "\x1b[3A" {
		t.Errorf("CursorUp(3) = %q, want %q", got, "\x1b[3A")
	}
}

// The color helpers are a fixed SGR table: each name must emit exactly
// its own code, so a transposed constant shows up here instead of in
// terminal output. The table is the assertion - this is the contract
// the CLI palette in render/cli is built on.
func Test_Colors_ReturnsExactCodes(t *testing.T) {
	tests := []struct {
		name string
		got  ANSI
		want string
	}{
		{"foreground black", Black(), "\x1b[30m"},
		{"foreground red", Red(), "\x1b[31m"},
		{"foreground green", Green(), "\x1b[32m"},
		{"foreground yellow", Yellow(), "\x1b[33m"},
		{"foreground blue", Blue(), "\x1b[34m"},
		{"foreground magenta", Magenta(), "\x1b[35m"},
		{"foreground cyan", Cyan(), "\x1b[36m"},
		{"foreground white", White(), "\x1b[37m"},
		{"bright black", BrightBlack(), "\x1b[90m"},
		{"bright red", BrightRed(), "\x1b[91m"},
		{"bright green", BrightGreen(), "\x1b[92m"},
		{"bright yellow", BrightYellow(), "\x1b[93m"},
		{"bright blue", BrightBlue(), "\x1b[94m"},
		{"bright magenta", BrightMagenta(), "\x1b[95m"},
		{"bright cyan", BrightCyan(), "\x1b[96m"},
		{"bright white", BrightWhite(), "\x1b[97m"},
		{"bold", ANSI{}.Bold(), "\x1b[1m"},
		{"dim", ANSI{}.Dim(), "\x1b[2m"},
		{"underline", ANSI{}.Underline(), "\x1b[4m"},
		{"reverse", ANSI{}.Reverse(), "\x1b[7m"},
		{"bg black", ANSI{}.BgBlack(), "\x1b[40m"},
		{"bg red", ANSI{}.BgRed(), "\x1b[41m"},
		{"bg green", ANSI{}.BgGreen(), "\x1b[42m"},
		{"bg yellow", ANSI{}.BgYellow(), "\x1b[43m"},
		{"bg blue", ANSI{}.BgBlue(), "\x1b[44m"},
		{"bg magenta", ANSI{}.BgMagenta(), "\x1b[45m"},
		{"bg cyan", ANSI{}.BgCyan(), "\x1b[46m"},
		{"bg white", ANSI{}.BgWhite(), "\x1b[47m"},
		{"bg bright black", ANSI{}.BgBrightBlack(), "\x1b[100m"},
		{"bg bright red", ANSI{}.BgBrightRed(), "\x1b[101m"},
		{"bg bright green", ANSI{}.BgBrightGreen(), "\x1b[102m"},
		{"bg bright yellow", ANSI{}.BgBrightYellow(), "\x1b[103m"},
		{"bg bright blue", ANSI{}.BgBrightBlue(), "\x1b[104m"},
		{"bg bright magenta", ANSI{}.BgBrightMagenta(), "\x1b[105m"},
		{"bg bright cyan", ANSI{}.BgBrightCyan(), "\x1b[106m"},
		{"bg bright white", ANSI{}.BgBrightWhite(), "\x1b[107m"},
	}

	for _, tt := range tests {
		if got := tt.got.String(); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func Test_EraseConstants_ReturnsExactSequences(t *testing.T) {
	if EraseLine != "\x1b[2K" {
		t.Errorf("EraseLine = %q, want %q", EraseLine, "\x1b[2K")
	}
	if EraseToEnd != "\x1b[J" {
		t.Errorf("EraseToEnd = %q, want %q", EraseToEnd, "\x1b[J")
	}
	if Reset != "\x1b[0m" {
		t.Errorf("Reset = %q, want %q", Reset, "\x1b[0m")
	}
}
