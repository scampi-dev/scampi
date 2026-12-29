// SPDX-License-Identifier: GPL-3.0-only

//go:build unix

package osutil

import (
	"os"
	"slices"
	"syscall"
	"testing"
)

func Test_MainContextSignals_IncludesInterruptAndTerminate(t *testing.T) {
	if !slices.Contains(MainContextSignals, os.Signal(syscall.SIGINT)) {
		t.Errorf("MainContextSignals %v missing SIGINT", MainContextSignals)
	}
	if !slices.Contains(MainContextSignals, os.Signal(syscall.SIGTERM)) {
		t.Errorf("MainContextSignals %v missing SIGTERM", MainContextSignals)
	}
}
