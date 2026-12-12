// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"context"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/lang/eval"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

// MemTargetConfig is the linker-mapped config for a
// `test.target_in_memory(...)` call. The Initial and Expect fields
// hold the raw eval StructVals so the constructor can interpret them
// against runtime mock state - typed as eval.Value (narrower than
// `any`) so the linker preserves the raw eval StructVals instead
// of converting them to Go-native types. This lets Create() read
// the nested matcher shapes directly.
type MemTargetConfig struct {
	Name    string
	Initial eval.Value
	Expect  eval.Value
}

// MemTargetKind is the spec.TargetKind implementation for
// `test.target_in_memory(...)`. Each Create call constructs a fresh
// target.MemTarget seeded from the `initial` field, registers it
// with the bound TestRegistry alongside the `expect` field, and
// returns the mock to the engine.
type MemTargetKind struct {
	Registry *TestRegistry
}

// Kind returns the dotted form so the linker's QualName lookup
// matches `test.target_in_memory` directly.
func (MemTargetKind) Kind() string   { return "test.target_in_memory" }
func (MemTargetKind) NewConfig() any { return &MemTargetConfig{} }

func (t MemTargetKind) Create(
	_ context.Context,
	_ controller.Controller,
	tgt spec.DeclaredTarget,
) (target.Target, error) {
	cfg, ok := tgt.Config.(*MemTargetConfig)
	if !ok {
		return nil, &TestSetupError{
			Reason: "MemTargetKind.Create: wrong config type",
		}
	}

	mock := target.NewMemTarget()
	if initial, ok := cfg.Initial.(*eval.StructVal); ok {
		seedMemTarget(mock, initial)
	}

	if t.Registry != nil {
		entry := MemTargetEntry{
			Name: cfg.Name,
			Mock: mock,
		}
		if expect, ok := cfg.Expect.(*eval.StructVal); ok {
			entry.Expect = expect
		}
		if initial, ok := cfg.Initial.(*eval.StructVal); ok {
			entry.Initial = initial
		}
		// Dedupe by name - multi-deploy tests trigger Create once
		// per Config but want to share a single backing
		// MemTarget so the verifier sees the combined state.
		canonical, err := t.Registry.AddMemTarget(entry)
		if err != nil {
			return nil, err
		}
		return canonical.Mock, nil
	}
	return mock, nil
}

// Seeding
// -----------------------------------------------------------------------------

// seedMemTarget reads the `initial` StructVal from a
// test.target_in_memory call and pre-populates the mock's state
// maps. Slot fields that are absent or the wrong shape are skipped
// - type-checking has already validated structure, so this is just
// a lenient runtime walk.
func seedMemTarget(mock *target.MemTarget, initial *eval.StructVal) {
	if initial == nil {
		return
	}
	seedFiles(mock, initial.Fields["files"])
	seedPackages(mock, initial.Fields["packages"])
	seedServices(mock, initial.Fields["services"])
	seedDirs(mock, initial.Fields["dirs"])
	seedSymlinks(mock, initial.Fields["symlinks"])
}

func seedFiles(mock *target.MemTarget, raw eval.Value) {
	mp, ok := raw.(*eval.MapVal)
	if !ok {
		return
	}
	for i, k := range mp.Keys {
		path, ok := k.(*eval.StringVal)
		if !ok {
			continue
		}
		// File values are source composables - for the simple
		// `posix.source_inline { content = "..." }` case the
		// content is a literal string we can drop straight into
		// the mock's Files map. Other source kinds are seeded as
		// empty placeholders for now (Phase 5 follow-up).
		src, ok := mp.Values[i].(*eval.StructVal)
		if !ok {
			continue
		}
		mock.Files[path.V] = []byte(extractInlineContent(src))
		mock.Modes[path.V] = 0o644
		mock.Owners[path.V] = target.Owner{User: "testuser", Group: "testgroup"}
	}
}

func seedPackages(mock *target.MemTarget, raw eval.Value) {
	list, ok := raw.(*eval.ListVal)
	if !ok {
		return
	}
	for _, item := range list.Items {
		s, ok := item.(*eval.StringVal)
		if !ok {
			continue
		}
		mock.Pkgs[s.V] = true
	}
}

func seedServices(mock *target.MemTarget, raw eval.Value) {
	mp, ok := raw.(*eval.MapVal)
	if !ok {
		return
	}
	for i, k := range mp.Keys {
		name, ok := k.(*eval.StringVal)
		if !ok {
			continue
		}
		state, ok := mp.Values[i].(*eval.StringVal)
		if !ok {
			continue
		}
		// posix.ServiceState variants - running and "transient"
		// states (restarted, reloaded) all imply "running" at
		// seed time. stopped is the only false case.
		mock.Services[name.V] = state.V != "stopped"
		mock.EnabledServices[name.V] = mock.Services[name.V]
	}
}

func seedDirs(mock *target.MemTarget, raw eval.Value) {
	list, ok := raw.(*eval.ListVal)
	if !ok {
		return
	}
	for _, item := range list.Items {
		s, ok := item.(*eval.StringVal)
		if !ok {
			continue
		}
		mock.Dirs[s.V] = 0o755
	}
}

func seedSymlinks(mock *target.MemTarget, raw eval.Value) {
	mp, ok := raw.(*eval.MapVal)
	if !ok {
		return
	}
	for i, k := range mp.Keys {
		link, ok := k.(*eval.StringVal)
		if !ok {
			continue
		}
		dest, ok := mp.Values[i].(*eval.StringVal)
		if !ok {
			continue
		}
		mock.Symlinks[link.V] = dest.V
	}
}

// Helpers
// -----------------------------------------------------------------------------

func extractInlineContent(sv *eval.StructVal) string {
	if sv == nil {
		return ""
	}
	if c, ok := sv.Fields["content"].(*eval.StringVal); ok {
		return c.V
	}
	return ""
}

// TestSetupError wraps mistakes in test framework wiring (wrong
// config type from the linker, etc.) so they surface as typed
// errors instead of panicking.
type TestSetupError struct {
	Reason string
}

func (e *TestSetupError) Error() string { return "testkit: " + e.Reason }
