// SPDX-License-Identifier: GPL-3.0-only

package osutil

import (
	"testing"
)

func Test_RunFuzzyFinder_ReturnsFinderOutput(t *testing.T) {
	// cat echoes its stdin, standing in for a finder that picks the
	// whole list: the selection comes back trimmed.
	got, err := RunFuzzyFinder("cat", []string{"/etc/a.conf", "/etc/b.conf"})
	if err != nil {
		t.Fatalf("RunFuzzyFinder(cat): %v", err)
	}
	want := "/etc/a.conf\n/etc/b.conf"
	if got != want {
		t.Errorf("RunFuzzyFinder(cat) = %q, want %q", got, want)
	}
}

func Test_RunFuzzyFinder_ReturnsEmptyOnCancel(t *testing.T) {
	// false exits 1 like a cancelled fzf/sk session: empty, no error.
	got, err := RunFuzzyFinder("false", []string{"/etc/a.conf"})
	if err != nil {
		t.Fatalf("RunFuzzyFinder(false): %v", err)
	}
	if got != "" {
		t.Errorf("RunFuzzyFinder(false) = %q, want empty", got)
	}
}

func Test_RunFuzzyFinder_ReportsMissingFinder(t *testing.T) {
	got, err := RunFuzzyFinder("scampi-no-such-finder", []string{"/etc/a.conf"})
	if err == nil {
		t.Fatal("RunFuzzyFinder(missing): want error, got nil")
	}
	if got != "" {
		t.Errorf("RunFuzzyFinder(missing) = %q, want empty", got)
	}
}
