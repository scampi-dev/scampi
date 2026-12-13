// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"errors"
	"testing"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
)

// recordingOutput captures emitted events. Discard supplies the rest of the
// Output surface.
type recordingOutput struct {
	diagnostic.Discard
	events []event.Event
}

func (r *recordingOutput) RenderEvent(ev event.Event) { r.events = append(r.events, ev) }

func recordingCtx(t *testing.T) (diagnostic.Ctx, *recordingOutput) {
	t.Helper()
	out := &recordingOutput{}
	return diagnostic.NewCtx(t.Context(), diagnostic.NewEmitter(diagnostic.Policy{}, out)), out
}

// untypedPlanStepKind fails to plan with an error carrying no diagnostic, the
// shape every StepKind returns on a config type mismatch.
type untypedPlanStepKind struct{ kind string }

func (u untypedPlanStepKind) Kind() string   { return u.kind }
func (u untypedPlanStepKind) NewConfig() any { return nil }

func (u untypedPlanStepKind) Plan(spec.DeclaredStep) (spec.Step, error) {
	return nil, errors.New("config type mismatch")
}

// healthyStepKind plans successfully, standing in for the rest of the config.
type healthyStepKind struct{ kind string }

func (h healthyStepKind) Kind() string   { return h.kind }
func (h healthyStepKind) NewConfig() any { return nil }

func (h healthyStepKind) Plan(d spec.DeclaredStep) (spec.Step, error) {
	return &mockResourceStep{desc: d.Desc, kind: h.kind}, nil
}

func declaredStep(kind spec.StepKind, desc string, line int) spec.DeclaredStep {
	return spec.DeclaredStep{
		Type: kind,
		Desc: desc,
		Span: spec.Span{Filename: "main.scampi", StartLine: line, EndLine: line},
	}
}

func eventIDs(events []event.Event) []string {
	ids := make([]string, 0, len(events))
	for _, ev := range events {
		switch e := ev.(type) {
		case event.Error:
			ids = append(ids, string(e.Template.ID))
		case event.Warning:
			ids = append(ids, string(e.Template.ID))
		case event.Info:
			ids = append(ids, string(e.Template.ID))
		default:
			ids = append(ids, "?")
		}
	}
	return ids
}

// Test_PlanSteps_ReportsUntypedStepError pins that a planning error with no
// diagnostic of its own still reaches the renderer. It used to be swallowed by
// emitScopedDiagnostic and the step dropped with nothing printed.
func Test_PlanSteps_ReportsUntypedStepError(t *testing.T) {
	ctx, out := recordingCtx(t)

	declared := []spec.DeclaredStep{
		declaredStep(untypedPlanStepKind{kind: "broken"}, "the broken one", 7),
	}

	steps, _, _, causes := planSteps(declared, ctx, capability.Capability(0))

	if len(steps) != 0 {
		t.Errorf("unplannable step was kept: %d steps", len(steps))
	}
	if len(causes) != 1 {
		t.Fatalf("causes: got %d, want 1", len(causes))
	}

	var planErr StepPlanError
	if !errors.As(causes[0], &planErr) {
		t.Fatalf("cause is not a StepPlanError: %#v", causes[0])
	}
	if planErr.StepKind != "broken" {
		t.Errorf("StepKind: got %q, want %q", planErr.StepKind, "broken")
	}
	if planErr.Span.StartLine != 7 {
		t.Errorf("span lost: got line %d, want 7", planErr.Span.StartLine)
	}

	if ids := eventIDs(out.events); len(ids) != 1 || ids[0] != string(CodeStepPlanFailed) {
		t.Errorf("emitted events: got %v, want [%s]", ids, CodeStepPlanFailed)
	}
}

// Test_Plan_AbortsOnDroppedStep is the bug from #485: planning dropped the
// broken step, planning of the healthy one succeeded, and the run proceeded to
// apply the remainder and report converged.
func Test_Plan_AbortsOnDroppedStep(t *testing.T) {
	ctx, _ := recordingCtx(t)

	cfg := spec.Config{
		DeployName: "web",
		TargetName: "host",
		Steps: []spec.DeclaredStep{
			declaredStep(healthyStepKind{kind: "fine"}, "the fine one", 3),
			declaredStep(untypedPlanStepKind{kind: "broken"}, "the broken one", 7),
		},
	}

	_, _, _, err := plan(cfg, ctx, capability.Capability(0))
	if err == nil {
		t.Fatal("plan succeeded with an unplannable step")
	}

	var abort AbortError
	if !errors.As(err, &abort) {
		t.Fatalf("error is not an AbortError: %#v", err)
	}
	if len(abort.Causes) != 1 {
		t.Fatalf("abort causes: got %d, want 1", len(abort.Causes))
	}
}

// Test_PlanHooks_AbortsOnDroppedStep covers the same hole in the hook path,
// where a failing hook step dropped the whole hook just as quietly.
func Test_PlanHooks_AbortsOnDroppedStep(t *testing.T) {
	ctx, out := recordingCtx(t)

	hooks := map[string][]spec.DeclaredStep{
		"reload": {declaredStep(untypedPlanStepKind{kind: "broken"}, "reload nginx", 11)},
	}

	planned, causes := planHooks(hooks, ctx, capability.Capability(0))

	if len(planned) != 0 {
		t.Errorf("broken hook was kept: %v", planned)
	}
	if len(causes) != 1 {
		t.Fatalf("causes: got %d, want 1", len(causes))
	}
	if ids := eventIDs(out.events); len(ids) != 1 || ids[0] != string(CodeStepPlanFailed) {
		t.Errorf("emitted events: got %v, want [%s]", ids, CodeStepPlanFailed)
	}
}
