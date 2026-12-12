// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"errors"
	"testing"

	"scampi.dev/scampi/internal/lang/eval"
	"scampi.dev/scampi/internal/target"
)

// Registry dedup
// -----------------------------------------------------------------------------

// The same declaration reaching Create twice (one call per deploy in a
// multi-deploy test) must share one mock, so the verifier sees the combined
// post-apply state.
func Test_AddMemTarget_DedupesByName(t *testing.T) {
	reg := NewTestRegistry()
	shared := &eval.StructVal{}

	entry1, err := reg.AddMemTarget(MemTargetEntry{
		Name:   "m",
		Mock:   target.NewMemTarget(),
		Expect: shared,
	})
	if err != nil {
		t.Fatalf("first AddMemTarget: %v", err)
	}
	entry2, err := reg.AddMemTarget(MemTargetEntry{
		Name:   "m",
		Mock:   target.NewMemTarget(),
		Expect: shared,
	})
	if err != nil {
		t.Fatalf("second AddMemTarget: %v", err)
	}
	if entry1.Mock != entry2.Mock {
		t.Errorf("second AddMemTarget should return the first mock")
	}
	if len(reg.MemTargets()) != 1 {
		t.Errorf("expected 1 entry, got %d", len(reg.MemTargets()))
	}
}

// Two distinct declarations sharing a name is a different thing entirely:
// one mock between them, and the loser's expect tree disappears.
func Test_AddMemTarget_RejectsDistinctDuplicates(t *testing.T) {
	reg := NewTestRegistry()

	if _, err := reg.AddMemTarget(MemTargetEntry{
		Name:   "m",
		Mock:   target.NewMemTarget(),
		Expect: &eval.StructVal{},
	}); err != nil {
		t.Fatalf("first AddMemTarget: %v", err)
	}

	_, err := reg.AddMemTarget(MemTargetEntry{
		Name:   "m",
		Mock:   target.NewMemTarget(),
		Expect: &eval.StructVal{},
	})
	if err == nil {
		t.Fatal("expected an error for two distinct same-named mocks")
	}
	var dup *DuplicateMockError
	if !errors.As(err, &dup) {
		t.Fatalf("expected DuplicateMockError, got %T: %v", err, err)
	}
	if dup.Name != "m" {
		t.Errorf("name: got %q, want %q", dup.Name, "m")
	}
}

// A differing initial block counts as a distinct declaration too: its seed
// state would be discarded just as silently.
func Test_AddMemTarget_RejectsDifferingInitial(t *testing.T) {
	reg := NewTestRegistry()
	shared := &eval.StructVal{}

	if _, err := reg.AddMemTarget(MemTargetEntry{
		Name:    "m",
		Mock:    target.NewMemTarget(),
		Expect:  shared,
		Initial: &eval.StructVal{},
	}); err != nil {
		t.Fatalf("first AddMemTarget: %v", err)
	}

	_, err := reg.AddMemTarget(MemTargetEntry{
		Name:    "m",
		Mock:    target.NewMemTarget(),
		Expect:  shared,
		Initial: &eval.StructVal{},
	})
	if err == nil {
		t.Fatal("expected an error for differing initial blocks")
	}
}
