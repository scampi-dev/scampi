// SPDX-License-Identifier: GPL-3.0-only

package eval

import (
	"slices"
	"testing"
)

// Test_WalkResult_OrdersBindingsByDeclaration pins #550 at its source. The
// linker decides which of two same-named targets was declared first from this
// walk, so a map range here made that diagnostic blame a random one of the
// two. The repeat count is the point: a single pass agrees with map order
// often enough to pass by luck.
func Test_WalkResult_OrdersBindingsByDeclaration(t *testing.T) {
	const src = `module main

let alpha = "a"
let bravo = "b"
let charlie = "c"
let delta = "d"
let echo = "e"
let foxtrot = "f"
let golf = "g"
let hotel = "h"
`
	want := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel"}

	for range 50 {
		r := evalSrc(t, src)

		// BindingOrder carries stub and module registrations too; the user's
		// own lets are what must stay in source order.
		var lets []string
		for _, name := range r.BindingOrder {
			if slices.Contains(want, name) {
				lets = append(lets, name)
			}
		}
		if !slices.Equal(lets, want) {
			t.Fatalf("binding order: got %v, want %v", lets, want)
		}

		// The walk also visits stub registrations, which are registered before
		// the file is evaluated, so the user's lets are the tail.
		var seen []string
		WalkResult(r, func(v Value) bool {
			if s, ok := v.(*StringVal); ok {
				seen = append(seen, s.V)
			}
			return true
		})
		wantValues := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
		if len(seen) < len(wantValues) {
			t.Fatalf("walk visited %d strings, want at least %d", len(seen), len(wantValues))
		}
		tail := seen[len(seen)-len(wantValues):]
		if !slices.Equal(tail, wantValues) {
			t.Fatalf("walk order: got %v, want %v", tail, wantValues)
		}
	}
}
