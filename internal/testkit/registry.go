// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"sync"

	"scampi.dev/scampi/internal/lang/eval"
	"scampi.dev/scampi/internal/target"
)

// TestRegistry holds all mock targets constructed during a single
// test run, paired with the `expect` value tree carried by their
// constructor calls. The runner builds a fresh registry per run,
// hands it to the engine via target type bindings, and walks it
// after engine.Apply to verify each entry.
type TestRegistry struct {
	mu         sync.Mutex
	memTargets []MemTargetEntry
}

// MemTargetEntry pairs an in-memory POSIX mock with the expectations
// declared on its constructor call.
type MemTargetEntry struct {
	Name    string
	Mock    *target.MemTarget
	Expect  *eval.StructVal // the `expect` field, may be nil
	Initial *eval.StructVal // the `initial` field, may be nil
}

// NewTestRegistry returns a fresh empty registry.
func NewTestRegistry() *TestRegistry {
	return &TestRegistry{}
}

// AddMemTarget records a new in-memory POSIX mock with its
// expectations. Called by MemTargetKind.Create during link.
//
// Returns the canonical entry for the given name - either a fresh
// one (newly registered) or the existing entry if one is already
// registered with that name. Multi-deploy tests rely on this: each
// engine.New call wraps a separate Config and triggers its
// own MemTargetKind.Create, but we want all of them to share the
// same MemTarget so the verifier sees the combined post-apply state.
//
// WARN: dedupe only when it is the SAME declaration arriving twice,
// identified by the value pointers. Two distinct declarations sharing a
// name must be an error: they get one mock between them, so the loser's
// expectations and seed state vanish and the run still reports passed.
//
// NOTE: that error is unreachable through the linker today, because
// DeclaredConfig.Targets is a name-keyed map and collapses same-named
// declarations before Create sees both (#507). The guard stays as the
// backstop for when that is fixed.
func (r *TestRegistry) AddMemTarget(e MemTargetEntry) (MemTargetEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.memTargets {
		if existing.Name != e.Name {
			continue
		}
		if existing.Expect == e.Expect && existing.Initial == e.Initial {
			return existing, nil
		}
		return MemTargetEntry{}, &DuplicateMockError{Name: e.Name}
	}
	r.memTargets = append(r.memTargets, e)
	return e, nil
}

// MemTargets returns a snapshot of every in-memory POSIX mock
// registered so far. Used by the verifier after engine.Apply.
func (r *TestRegistry) MemTargets() []MemTargetEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]MemTargetEntry, len(r.memTargets))
	copy(out, r.memTargets)
	return out
}
