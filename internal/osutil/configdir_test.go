// SPDX-License-Identifier: GPL-3.0-only

package osutil

import (
	"os"
	"path/filepath"
	"testing"
)

func Test_UserConfigDir_ResolvesAbsoluteXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	got, err := UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	if got != dir {
		t.Errorf("UserConfigDir = %q, want %q", got, dir)
	}
}

func Test_UserConfigDir_FallsBackForRelativeXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", filepath.Join("relative", "config"))

	home := t.TempDir()
	t.Setenv("HOME", home)

	want, werr := os.UserConfigDir()
	if werr != nil {
		t.Skipf("os.UserConfigDir unavailable: %v", werr)
	}

	got, err := UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	if got != want {
		t.Errorf("UserConfigDir = %q, want OS default %q", got, want)
	}
}

func Test_UserConfigDir_FallsBackWhenXDGUnset(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", t.TempDir())

	want, werr := os.UserConfigDir()
	if werr != nil {
		t.Skipf("os.UserConfigDir unavailable: %v", werr)
	}

	got, err := UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	if got != want {
		t.Errorf("UserConfigDir = %q, want OS default %q", got, want)
	}
}
