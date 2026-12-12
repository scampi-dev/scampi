// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/result"
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

// orderOp is a minimal op for plan-shape tests: identity + deps, no behavior.
type orderOp struct {
	deps []spec.Op
}

func (o *orderOp) Step() spec.Step { return nil }

func (o *orderOp) Check(
	context.Context,
	controller.Controller,
	target.Target,
) (spec.CheckResult, []spec.DriftDetail, error) {
	return spec.CheckUnknown, nil, nil
}

func (o *orderOp) Execute(context.Context, controller.Controller, target.Target) (spec.Result, error) {
	return spec.Result{}, nil
}

func (o *orderOp) DependsOn() []spec.Op                        { return o.deps }
func (o *orderOp) RequiredCapabilities() capability.Capability { return capability.None }

// buildPlan must return nodes in declaration order: StepReport.Ops and
// event.Result.Ops inherit it, so it is a determinism contract, not an
// implementation detail (#440). Map iteration order passing by luck is
// probabilistic, so hammer it.
func Test_BuildPlan_PreservesDeclarationOrder(t *testing.T) {
	for range 50 {
		ops := make([]spec.Op, 12)
		for i := range ops {
			op := &orderOp{}
			if i > 0 {
				// A shared dep so order survives graphs with edges, not just
				// independent ops.
				op.deps = []spec.Op{ops[0]}
			}
			ops[i] = op
		}

		nodes, err := buildPlan(ops)
		if err != nil {
			t.Fatalf("buildPlan: %v", err)
		}
		if len(nodes) != len(ops) {
			t.Fatalf("node count: got %d, want %d", len(nodes), len(ops))
		}
		for i, n := range nodes {
			if n.op != ops[i] {
				t.Fatalf("node %d out of declaration order", i)
			}
		}
	}
}

// Op timeouts
// -----------------------------------------------------------------------------

// slowOp blocks until its context is done, so the engine's own per-op
// deadline is what ends it.
type slowOp struct {
	timeout time.Duration
}

func (o *slowOp) Step() spec.Step        { return nil }
func (o *slowOp) Timeout() time.Duration { return o.timeout }
func (o *slowOp) DependsOn() []spec.Op   { return nil }
func (o *slowOp) Desc() string           { return "slow" }
func (o *slowOp) ID() string             { return "slow" }
func (o *slowOp) RequiredCapabilities() capability.Capability {
	return capability.None
}

func (o *slowOp) Check(
	ctx context.Context,
	_ controller.Controller,
	_ target.Target,
) (spec.CheckResult, []spec.DriftDetail, error) {
	<-ctx.Done()
	return spec.CheckUnknown, nil, ctx.Err()
}

func (o *slowOp) Execute(
	ctx context.Context,
	_ controller.Controller,
	_ target.Target,
) (spec.Result, error) {
	<-ctx.Done()
	return spec.Result{}, ctx.Err()
}

// A target slower than the op budget is a runtime condition. It has to
// arrive as a typed diagnostic, not as a raw DeadlineExceeded that
// panicIfNotAbortError reports as a bug in scampi.
func Test_RunChecks_ReportsOpTimeout(t *testing.T) {
	nodes, err := buildPlan([]spec.Op{&slowOp{timeout: 10 * time.Millisecond}})
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}

	em := diagnostic.NewEmitter(diagnostic.Policy{}, diagnostic.Discard{})
	ctx := diagnostic.NewCtx(t.Context(), em)
	s := &scheduler{ctl: controller.NewMem(), tgt: target.NewMemTarget(), ctx: ctx}

	checkErr := s.runChecks(nodes)
	if checkErr == nil {
		t.Fatal("expected the op budget to expire")
	}

	var abort AbortError
	if !errors.As(checkErr, &abort) {
		t.Fatalf("expected AbortError, got %T: %v", checkErr, checkErr)
	}
	var timeout OpTimeoutError
	if !errors.As(abort.Causes[0], &timeout) {
		t.Fatalf("expected OpTimeoutError cause, got %T: %v", abort.Causes[0], abort.Causes[0])
	}
	if timeout.Phase != "check" {
		t.Errorf("phase: got %q, want %q", timeout.Phase, "check")
	}

	// The whole point: this must not be the BUG path.
	if got := panicIfNotAbortError(checkErr); got == nil {
		t.Error("expected the abort to survive panicIfNotAbortError")
	}
}

// A deadline the engine did not set (a target's own dial timeout) still must
// not panic.
func Test_PanicIfNotAbortError_MapsDeadlineExceeded(t *testing.T) {
	got := panicIfNotAbortError(errs.WrapErrf(context.DeadlineExceeded, "dialing host"))

	var timeout TimeoutError
	if !errors.As(got, &timeout) {
		t.Fatalf("expected TimeoutError, got %T: %v", got, got)
	}
	if !strings.Contains(got.Error(), "dialing host") {
		t.Errorf("cause dropped from the message: %v", got)
	}
}

// Stale-satisfied propagation
// -----------------------------------------------------------------------------

// cacheOp models a dependency that replaces shared state when it runs, like
// the download op refreshing a cached file.
type cacheOp struct {
	mu      sync.Mutex
	fresh   *bool
	checkAs spec.CheckResult
}

func (o *cacheOp) Step() spec.Step { return nil }

func (o *cacheOp) Check(
	context.Context,
	controller.Controller,
	target.Target,
) (spec.CheckResult, []spec.DriftDetail, error) {
	return o.checkAs, nil, nil
}

func (o *cacheOp) Execute(
	context.Context,
	controller.Controller,
	target.Target,
) (spec.Result, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	*o.fresh = true
	return spec.Result{Changed: true}, nil
}

func (o *cacheOp) DependsOn() []spec.Op                        { return nil }
func (o *cacheOp) RequiredCapabilities() capability.Capability { return capability.None }

// consumerOp models a dependent that compares itself against the shared
// state, reporting Satisfied while that state is stale. That is exactly what
// a copy op does when it compares the destination against a cache its
// download op has not refreshed yet.
type consumerOp struct {
	mu       sync.Mutex
	fresh    *bool
	deps     []spec.Op
	executed bool
}

func (o *consumerOp) Step() spec.Step { return nil }

func (o *consumerOp) Check(
	context.Context,
	controller.Controller,
	target.Target,
) (spec.CheckResult, []spec.DriftDetail, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if *o.fresh {
		return spec.CheckUnsatisfied, nil, nil
	}
	return spec.CheckSatisfied, nil, nil
}

func (o *consumerOp) Execute(
	context.Context,
	controller.Controller,
	target.Target,
) (spec.Result, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.executed = true
	return spec.Result{Changed: true}, nil
}

func (o *consumerOp) DependsOn() []spec.Op                        { return o.deps }
func (o *consumerOp) RequiredCapabilities() capability.Capability { return capability.None }

func (o *consumerOp) ran() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.executed
}

// runOps drives one step's op DAG exactly the way runStep does: one Check
// pass, then execute whatever is left unsatisfied.
func runOps(t *testing.T, ops []spec.Op) {
	t.Helper()

	nodes, err := buildPlan(ops)
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}

	em := diagnostic.NewEmitter(diagnostic.Policy{}, diagnostic.Discard{})
	ctx := diagnostic.NewCtx(t.Context(), em)

	s := &scheduler{ctl: controller.NewMem(), tgt: target.NewMemTarget()}
	grp, gctx := errgroup.WithContext(ctx)
	s.grp = grp
	s.ctx = ctx.With(gctx)

	if err := s.runChecks(nodes); err != nil {
		t.Fatalf("runChecks: %v", err)
	}
	s.initPending(nodes)

	// Same lock runStep takes: scheduled goroutines decrement pending on
	// their dependents while this loop is still reading node state.
	s.mu.Lock()
	for _, n := range nodes {
		if !n.satisfied && n.pending == 0 {
			s.schedule(n)
		}
	}
	s.mu.Unlock()

	if err := s.grp.Wait(); err != nil {
		t.Fatalf("execute: %v", err)
	}
}

// A dependent Check'd against state its dependency is about to replace must
// still run, or the run reports success with the destination a full run
// behind.
func Test_RunStep_ExecutesDependentsOfChangedDeps(t *testing.T) {
	fresh := false
	dep := &cacheOp{fresh: &fresh, checkAs: spec.CheckUnsatisfied}
	consumer := &consumerOp{fresh: &fresh, deps: []spec.Op{dep}}

	runOps(t, []spec.Op{dep, consumer})

	if !fresh {
		t.Fatal("dependency did not execute, test setup is wrong")
	}
	if !consumer.ran() {
		t.Error("dependent was skipped even though its dependency executed")
	}
}

// The converged case must stay quiet, or the fix above degrades into
// "always execute everything".
func Test_RunStep_SkipsDependentsWhenDepsSatisfied(t *testing.T) {
	fresh := false
	dep := &cacheOp{fresh: &fresh, checkAs: spec.CheckSatisfied}
	consumer := &consumerOp{fresh: &fresh, deps: []spec.Op{dep}}

	runOps(t, []spec.Op{dep, consumer})

	if fresh {
		t.Error("satisfied dependency should not have executed")
	}
	if consumer.ran() {
		t.Error("satisfied dependent should not have executed")
	}
}

func Test_ClearStaleSatisfied_PropagatesThroughChains(t *testing.T) {
	a := &orderOp{}
	b := &orderOp{deps: []spec.Op{a}}
	c := &orderOp{deps: []spec.Op{b}}
	independent := &orderOp{}

	nodes, err := buildPlan([]spec.Op{a, b, c, independent})
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}

	nodes[0].satisfied = false
	for _, n := range nodes[1:] {
		n.satisfied = true
		n.outcome = result.OpSkipped
	}

	clearStaleSatisfied(nodes)

	for i, n := range nodes[:3] {
		if n.satisfied {
			t.Errorf("node %d still satisfied after an upstream op was cleared", i)
		}
	}
	for i, n := range nodes[1:3] {
		if n.outcome != opOutcomeUnknown {
			t.Errorf("node %d kept its skipped outcome", i+1)
		}
	}
	if !nodes[3].satisfied {
		t.Error("independent satisfied op was cleared")
	}
}
