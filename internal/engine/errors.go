// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
)

type AbortError struct {
	Causes []error
}

func (AbortError) Error() string {
	return "execution aborted"
}

// StepAbortedError signals that a step returned with one or more ops in
// model.OpAborted state when the originating diagnostic's impact didn't
// request a hard abort. The scheduler treats this as a real failure so
// downstream steps don't run against a broken upstream. The user-visible
// diagnostic has already been emitted; this error only carries propagation
// state - Unwrap exposes the original cause for errors.As callers.
type StepAbortedError struct {
	Cause error
}

func (e StepAbortedError) Error() string {
	if e.Cause == nil {
		return "step aborted"
	}
	return "step aborted: " + e.Cause.Error()
}

func (e StepAbortedError) Unwrap() error { return e.Cause }

// LoadConfigError is the fallback diagnostic emitted when the linker
// returns a non-diagnostic error (e.g. raw file-read failure). It
// guarantees the user sees *something* in the render pipeline rather
// than a silent abort.
type LoadConfigError struct {
	Cause error
	Span  spec.Span
}

func (e *LoadConfigError) Error() string {
	if e.Cause == nil {
		return "failed to load config"
	}
	return "failed to load config: " + e.Cause.Error()
}

func (e *LoadConfigError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeLoadConfigError,
			Text: "{{.Message}}",
			Hint: "check the config file path and any imported modules",
			Data: loadConfigErrorData{
				Message: e.Error(),
			},
			Span: &e.Span,
		},
	}
}

type loadConfigErrorData struct {
	Message string
}

// CancelledError is returned when execution is interrupted by a signal
// (e.g. Ctrl+C). This is normal control flow, not a bug.
type CancelledError struct{}

func (CancelledError) Error() string {
	return "interrupted"
}

// TimeoutError is returned when a deadline the engine did not set itself
// expires, such as a target's own dial timeout. Like CancelledError this is
// a runtime condition rather than a bug, so it carries its cause for the
// message instead of panicking.
type TimeoutError struct {
	Cause error
}

func (e TimeoutError) Error() string {
	if e.Cause == nil {
		return "timed out"
	}
	return "timed out: " + e.Cause.Error()
}

func (e TimeoutError) Unwrap() error { return e.Cause }

// OpTimeoutError is raised when the engine's own per-op deadline expires.
// Distinct from TimeoutError: here scampi set the budget, so the message has
// to say so, or the user goes looking for a timeout in their own config.
type OpTimeoutError struct {
	Op      string
	Phase   string
	Timeout time.Duration
}

func (e OpTimeoutError) Error() string {
	return fmt.Sprintf("op %q exceeded its %s budget during %s", e.Op, e.Timeout, e.Phase)
}

func (e OpTimeoutError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeOpTimeout,
			Text: `op "{{.Op}}" exceeded its {{.Timeout}} budget during {{.Phase}}`,
			Hint: "the target is slow or unreachable; check connectivity and load",
			Help: "scampi sets this budget, not your config. " +
				"A step kind can raise it by implementing spec.OpTimeout.",
			Data: e,
		},
	}
}

type CapabilityMismatchError struct {
	StepIndex    int
	StepKind     string
	RequiredCaps capability.Capability
	MissingCaps  capability.Capability
	ProvidedCaps capability.Capability
	Span         spec.Span
}

func (e CapabilityMismatchError) Error() string {
	return fmt.Sprintf(
		"step %q requires %s, but target only provides %s (missing: %s)",
		e.StepKind, e.RequiredCaps, e.ProvidedCaps, e.MissingCaps,
	)
}

func (e CapabilityMismatchError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeCapabilityMismatch,
			Text: `step "{{.StepKind}}" requires capabilities not provided by target`,
			Hint: "use a different target or remove incompatible steps",
			Help: "missing:  {{.MissingCaps}}\nrequired: {{.RequiredCaps}}\nprovided: {{.ProvidedCaps}}",
			Data: e,
			Span: &e.Span,
		},
	}
}

// StepPlanError carries a planning failure that produced no diagnostic of its
// own. Without it a non-Raisable error from StepKind.Plan - errs.BUG on a
// config type mismatch, for one - reached no renderer and the step was dropped
// from the plan silently.
type StepPlanError struct {
	StepIndex int
	StepKind  string
	StepDesc  string
	Cause     error
	Span      spec.Span
}

func (e StepPlanError) Error() string {
	return fmt.Sprintf("step %q could not be planned: %v", e.StepKind, e.Cause)
}

func (e StepPlanError) Unwrap() error { return e.Cause }

func (e StepPlanError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeStepPlanFailed,
			Text: `step "{{.StepKind}}" could not be planned`,
			Hint: "the step cannot run as declared - fix it or remove it",
			Help: "cause: {{.Cause}}",
			Data: e,
			Span: &e.Span,
		},
	}
}

// planDiagnosable makes a planning failure renderable. An error that carries no
// diagnostic of its own would otherwise be emitted nowhere, leaving the dropped
// step invisible in the output.
func planDiagnosable(err error, stepIdx int, decl spec.DeclaredStep) error {
	if _, ok := errors.AsType[diagnostic.Raisable](err); ok {
		return err
	}
	return StepPlanError{
		StepIndex: stepIdx,
		StepKind:  decl.Type.Kind(),
		StepDesc:  decl.Desc,
		Cause:     err,
		Span:      decl.Span,
	}
}

func panicIfNotAbortError(err error) error {
	if abort, ok := errors.AsType[AbortError](err); ok {
		return abort
	}
	if aborted, ok := errors.AsType[StepAbortedError](err); ok {
		return aborted
	}
	if errors.Is(err, context.Canceled) {
		return CancelledError{}
	}
	// A deadline the engine did not set itself: a target's own dial or I/O
	// timeout. Slow infrastructure is a runtime condition, not a bug in
	// scampi, so it must not reach the panic below.
	if errors.Is(err, context.DeadlineExceeded) {
		return TimeoutError{Cause: err}
	}
	// very cold codepath
	wrap := errs.BUG("Engine failed with non-signal error: %w", err)
	if pc, _, _, ok := runtime.Caller(1); ok {
		if details := runtime.FuncForPC(pc); details != nil {
			wrap = errs.BUG("%s failed with non-signal error: %w", details.Name(), err)
		}
	}
	panic(wrap)
}

// aborts reports whether ev requests execution abort. Only event.Error
// carries Impact; Warning/Info are advisories that never stop the run.
func aborts(ev event.Event) bool {
	e, ok := ev.(event.Error)
	return ok && e.Impact.ShouldAbort()
}

// emitScopedDiagnostic extracts diagnostic(s) from err and emits them.
// Returns the max impact and whether any diagnostic was emitted.
func emitScopedDiagnostic(ctx diagnostic.Ctx, err error) (diagnostic.Impact, bool) {
	if err == nil {
		return 0, false
	}

	if re, ok := errors.AsType[diagnostic.Raisable](err); ok {
		ev := re.Diagnostic()
		ctx.Emit(ev)
		if aborts(ev) {
			return diagnostic.ImpactAbort, true
		}
		return diagnostic.ImpactNone, true
	}

	return 0, false
}

// The scope parameters on these helpers are unused - diagnostic events
// do not carry a scope axis. The signatures persist to keep call sites
// stable; they can collapse to a single helper once the callers are
// touched for unrelated reasons.

func emitEngineDiagnostic(ctx diagnostic.Ctx, _ string, err error) (diagnostic.Impact, bool) {
	return emitScopedDiagnostic(ctx, err)
}

func emitPlanDiagnostic(ctx diagnostic.Ctx, _ int, _, _ string, err error) (diagnostic.Impact, bool) {
	return emitScopedDiagnostic(ctx, err)
}

func emitStepDiagnostic(ctx diagnostic.Ctx, _ int, _, _ string, err error) (diagnostic.Impact, bool) {
	return emitScopedDiagnostic(ctx, err)
}

func emitOpDiagnostic(ctx diagnostic.Ctx, _ int, _, _, _ string, err error) (diagnostic.Impact, bool) {
	return emitScopedDiagnostic(ctx, err)
}

// Resolution errors
// -----------------------------------------------------------------------------

type UnknownDeployBlockError struct {
	Name string
	Span spec.Span
}

func (e UnknownDeployBlockError) Error() string {
	return fmt.Sprintf("unknown deploy block %q", e.Name)
}

func (e UnknownDeployBlockError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeUnknownDeployBlock,
			Text: `unknown deploy block "{{.Name}}"`,
			Hint: "check that the deploy block name is spelled correctly",
			Data: e,
			Span: &e.Span,
		},
	}
}

type NoDeployBlocksError struct {
	Span spec.Span
}

func (NoDeployBlocksError) Error() string {
	return "no deploy blocks defined"
}

func (e NoDeployBlocksError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeNoDeployBlocks,
			Text: "no deploy blocks defined",
			Hint: "add at least one deploy block to the configuration",
			Data: e,
			Span: &e.Span,
		},
	}
}

type NoTargetsInDeployError struct {
	Deploy string
	Span   spec.Span
}

func (e NoTargetsInDeployError) Error() string {
	return fmt.Sprintf("deploy block %q has no targets", e.Deploy)
}

func (e NoTargetsInDeployError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeNoTargetsInDeploy,
			Text: `deploy block "{{.Deploy}}" has no targets`,
			Hint: "add at least one target to the deploy block's targets list",
			Data: e,
			Span: &e.Span,
		},
	}
}

type UnknownTargetError struct {
	Name   string
	Deploy string
	Span   spec.Span
}

func (e UnknownTargetError) Error() string {
	return fmt.Sprintf("unknown target %q referenced in deploy block %q", e.Name, e.Deploy)
}

func (e UnknownTargetError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeUnknownTarget,
			Text: `unknown target "{{.Name}}" referenced in deploy block "{{.Deploy}}"`,
			Hint: "check that the target is defined in the targets map",
			Data: e,
			Span: &e.Span,
		},
	}
}

type TargetNotInDeployError struct {
	Target string
	Deploy string
	Span   spec.Span
}

func (e TargetNotInDeployError) Error() string {
	return fmt.Sprintf("target %q is not in deploy block %q's target list", e.Target, e.Deploy)
}

func (e TargetNotInDeployError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeTargetNotInDeploy,
			Text: `target "{{.Target}}" is not in deploy block "{{.Deploy}}"'s target list`,
			Hint: "add the target to the deploy block's targets list or select a different target",
			Data: e,
			Span: &e.Span,
		},
	}
}

// Hook errors
// -----------------------------------------------------------------------------

type UnknownHookError struct {
	HookID   string
	StepKind string
	StepDesc string
	Span     spec.Span
}

func (e UnknownHookError) Error() string {
	return fmt.Sprintf("on_change references unknown hook %q", e.HookID)
}

func (e UnknownHookError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeUnknownHook,
			Text: `on_change references unknown hook "{{.HookID}}"`,
			Hint: `add hooks = {"{{.HookID}}": service(name="...", state="restarted")} to the deploy block`,
			Data: e,
			Span: &e.Span,
		},
	}
}

type HookCycleError struct {
	Chain []string
	Span  spec.Span
}

func (e HookCycleError) Error() string {
	return fmt.Sprintf("hook cycle detected: %s", strings.Join(e.Chain, " -> "))
}

func (e HookCycleError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeHookCycle,
			Text: "hook cycle detected",
			Hint: `{{join " -> " .Chain}}`,
			Data: e,
			Span: &e.Span,
		},
	}
}
