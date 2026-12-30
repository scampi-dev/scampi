// SPDX-License-Identifier: GPL-3.0-only

package diagnostic

import (
	"reflect"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
)

// OpDisplayID derives a display identifier for an op.
// Uses OpDescriber description ID if available, otherwise falls back to type name.
func OpDisplayID(op spec.Op) string {
	if d, ok := op.(spec.OpDescription); ok {
		if id := d.Describe().ID; id != "" {
			return string(id)
		}
	}
	// Fallback: use the struct type name
	t := reflect.TypeOf(op)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}

// Impact and its constants are aliases for the canonical types in
// event/. The diagnostic package re-exports them so producers that
// already import diagnostic don't also have to import event just to
// reference Impact.
type Impact = event.Impact

const (
	ImpactNone  = event.ImpactNone
	ImpactAbort = event.ImpactAbort
)

// Deferrable is implemented by errors that reference a missing resource which
// could be created by an upstream step. The engine uses this to defer aborts
// during check mode when an upstream step will provide the resource.
type Deferrable interface {
	DeferredResource() spec.Resource
}

// DirStepHint is implemented by errors that report a missing destination
// directory (copy, template). Before emitting such an error, the engine
// stamps the dir steps declared in the same deploy block onto it via
// WithDirSteps, so Diagnostic() can list them in the hint instead of the
// generic fallback. Errors that never pass through the engine (unit tests,
// direct op calls) simply keep an empty list and render the fallback hint.
type DirStepHint interface {
	error
	WithDirSteps(dirSteps []string) error
}

// Raisable is implemented by errors that map directly onto a
// renderable event (event.Error, event.Warning, or event.Info).
// Emitter.Raise routes Raisable errors through Emit; the engine
// type-switches on the returned concrete type to decide whether the
// diagnostic aborts execution (only event.Error carries Impact).
type Raisable interface {
	error
	Diagnostic() event.Event
}
