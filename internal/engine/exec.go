// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/diagnostic/result"
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/step/dir"
	"scampi.dev/scampi/internal/target"
)

const defaultOpTimeout = 30 * time.Second

const opOutcomeUnknown = result.OpOutcome(0xff)

func opTimeout(op spec.Op) time.Duration {
	if t, ok := op.(spec.OpTimeout); ok {
		return t.Timeout()
	}
	return defaultOpTimeout
}

// opDeadlineErr returns a typed timeout when the engine's own per-op budget
// is what expired, and nil otherwise.
//
// runCtx guards against misattribution: if the step context is already done,
// the run is being cancelled (or carries its own deadline) and the op's
// failure belongs to that, not to the op budget.
func opDeadlineErr(runCtx, opCtx context.Context, op spec.Op, phase string) error {
	if runCtx.Err() != nil {
		return nil
	}
	if !errors.Is(opCtx.Err(), context.DeadlineExceeded) {
		return nil
	}
	return OpTimeoutError{
		Op:      diagnostic.OpDisplayID(op),
		Phase:   phase,
		Timeout: opTimeout(op),
	}
}

func validateOpReport(r result.OpReport) {
	switch r.Outcome {
	case result.OpSucceeded:
		if r.Result == nil || r.Err != nil {
			panic(errs.BUG("succeeded op must have result only, had error: %w", r.Err))
		}
	case result.OpFailed, result.OpAborted:
		if r.Err == nil || r.Result != nil {
			panic(errs.BUG("failed/aborted op must have err only, had result: %+v", r.Result))
		}
	case result.OpSkipped, result.OpWouldChange:
		if r.Result != nil || r.Err != nil {
			panic(errs.BUG("skipped/would-change op must have no result or err"))
		}
	default:
		panic(errs.BUG("unknown op outcome"))
	}
}

type opNode struct {
	op         spec.Op
	deps       []*opNode
	dependents []*opNode

	indegree int // original dependency count
	pending  int // runtime counter

	satisfied bool

	outcome result.OpOutcome
	result  *spec.Result
	err     error
}

type scheduler struct {
	ctl controller.Controller
	tgt target.Target

	// step context
	deploy    event.DeployRef // lane identity, stamped on every emitted event
	actIdx    int
	actKind   string
	actDesc   string
	hookID    string // non-empty when running ops for a hook
	checkOnly bool   // true for check command (affects op event chattiness)

	// provided holds resources that upstream steps will provide once
	// applied. Used during check mode to defer abort errors for resources
	// that don't exist yet.
	provided map[spec.Resource]bool

	// dirSteps holds the paths created by dir steps in the same deploy
	// block. Stamped onto missing-destination-directory errors before
	// emission so their hints can list the dir steps that exist (#30).
	dirSteps []string

	mu      sync.Mutex
	results []spec.Result
	grp     *errgroup.Group
	ctx     diagnostic.Ctx
}

// stepRef and cause tag every event this scheduler emits with the step it
// belongs to and what triggered it (a hook, or nothing).
func (s *scheduler) stepRef() event.StepRef {
	return event.StepRef{Deploy: s.deploy, Index: s.actIdx, Kind: s.actKind, Desc: s.actDesc}
}

func (s *scheduler) cause() event.Cause {
	if s.hookID != "" {
		return event.Cause{Kind: event.CauseHook, Ref: s.hookID}
	}
	return event.Cause{}
}

// emitChanges fires Change events for each drift item discovered
// by Check. Phase indicates whether this is a would-change report
// (check-only) or a did-change report (after apply). One Change per
// drift entry preserves field-level granularity in the consumer.
func (s *scheduler) emitChanges(displayID string, phase event.ChangePhase, drift []spec.DriftDetail) {
	if len(drift) == 0 {
		return
	}
	step := s.stepRef()
	cause := s.cause()
	for _, d := range drift {
		s.ctx.Emit(event.Change{
			Time:      time.Now(),
			Phase:     phase,
			Step:      step,
			DisplayID: displayID,
			Drift:     d,
			Cause:     cause,
		})
	}
}

// emitExecuted fires a Change event for an op that actually mutated state
// during Apply. Drift content is empty here - the op signalled "I changed
// something" without a per-field diff; the consumer falls back to a signal-
// only line when Drift.Field == "".
func (s *scheduler) emitExecuted(displayID string) {
	s.ctx.Emit(event.Change{
		Time:      time.Now(),
		Phase:     event.ChangeExecuted,
		Step:      s.stepRef(),
		DisplayID: displayID,
		Cause:     s.cause(),
	})
}

// emitBegin fires the step-start event before a step's ops run, the live-region
// counterpart to emitResult. Out-of-band: it feeds the in-flight set, not the
// durable record.
func (s *scheduler) emitBegin() {
	s.ctx.Emit(event.Begin{
		Time:  time.Now(),
		Step:  s.stepRef(),
		Cause: s.cause(),
	})
}

// emitResult fires the step-completion event once a step has settled,
// carrying its verdict and op breakdown. The verdict honors check vs apply:
// in check mode a "would change" counts as Changed.
func (s *scheduler) emitResult(sum event.StepSummary, ops []string) {
	outcome := event.StepUnchanged
	switch {
	case sum.Failed+sum.Aborted > 0:
		outcome = event.StepFailed
	case s.checkOnly && sum.WouldChange > 0:
		outcome = event.StepChanged
	case !s.checkOnly && sum.Changed > 0:
		outcome = event.StepChanged
	}
	s.ctx.Emit(event.Result{
		Time:    time.Now(),
		Step:    s.stepRef(),
		Outcome: outcome,
		Summary: sum,
		Ops:     ops,
		Cause:   s.cause(),
	})
}

// opDisplayIDs returns the display IDs of a step's ops, in plan order, so the
// stream sink can list op-level detail for a satisfied step at -vv.
func opDisplayIDs(rep result.StepReport) []string {
	ids := make([]string, len(rep.Ops))
	for i, or := range rep.Ops {
		ids[i] = diagnostic.OpDisplayID(or.Op)
	}
	return ids
}

func (s *scheduler) schedule(n *opNode) {
	if n.satisfied {
		return
	}

	s.grp.Go(func() error {
		displayID := diagnostic.OpDisplayID(n.op)

		opCtx, opCancel := context.WithTimeout(s.ctx, opTimeout(n.op))
		defer opCancel()

		res, err := n.op.Execute(opCtx, s.ctl, s.tgt)
		if err != nil {
			if to := opDeadlineErr(s.ctx, opCtx, n.op, "execute"); to != nil {
				err = to
			}
		}
		err = s.withDirSteps(err)

		if err == nil && res.Changed {
			s.emitExecuted(displayID)
		}

		s.mu.Lock()
		defer s.mu.Unlock()

		if err != nil {
			n.outcome = result.OpFailed
			n.err = err
			n.result = nil
			return err
		}

		n.outcome = result.OpSucceeded
		n.err = nil
		n.result = &res
		s.results = append(s.results, res)

		// unblock unsatisfied dependents
		for _, d := range n.dependents {
			if d.satisfied {
				continue
			}

			d.pending--
			if d.pending == 0 {
				s.schedule(d)
			}
		}

		return nil
	})
}

func (s *scheduler) runChecks(nodes []*opNode) error {
	g, ctx := errgroup.WithContext(s.ctx)

	for _, n := range nodes {
		g.Go(func() error {
			displayID := diagnostic.OpDisplayID(n.op)

			opCtx, opCancel := context.WithTimeout(ctx, opTimeout(n.op))
			defer opCancel()

			res, drift, err := n.op.Check(opCtx, s.ctl, s.tgt)
			if err != nil {
				if to := opDeadlineErr(ctx, opCtx, n.op, "check"); to != nil {
					err = to
				}
				if s.isDeferred(err) {
					s.mu.Lock()
					n.outcome = result.OpWouldChange
					s.mu.Unlock()
					return nil
				}

				err = s.withDirSteps(err)
				impact, consumed := emitOpDiagnostic(s.ctx, s.actIdx, s.actKind, s.actDesc, displayID, err)

				if impact.ShouldAbort() {
					s.mu.Lock()
					n.outcome = result.OpAborted
					n.err = err
					s.mu.Unlock()
					return AbortError{Causes: []error{err}}
				}

				if !consumed {
					// Raw error (not a diagnostic) - propagate.
					return err
				}

				// Non-fatal diagnostic (warning) - proceed with the check result.
			}

			if !s.checkOnly {
				drift = nil
			}

			if s.checkOnly && res == spec.CheckUnsatisfied {
				s.emitChanges(displayID, event.ChangePlanned, drift)
			}

			s.mu.Lock()
			if res == spec.CheckSatisfied {
				n.satisfied = true
				n.outcome = result.OpSkipped
			} else {
				n.satisfied = false
			}
			s.mu.Unlock()
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}
	clearStaleSatisfied(nodes)
	return nil
}

// clearStaleSatisfied unmarks ops that Check found satisfied but whose
// dependencies are going to run anyway.
//
// WARN: Check runs once, for every op, before anything executes. So a
// dependent compares itself against pre-execution state. A copy op whose
// download op is about to replace the cached file reports Satisfied against
// the OLD cache, gets skipped, and leaves the destination one run behind
// while the run claims success.
//
// Re-running such an op is safe: every Execute re-verifies state, so a
// needless re-run is a no-op rather than a double write. Fixpoint rather than
// a topological walk because node order is not guaranteed topological; it
// terminates because the flag only ever goes true to false.
func clearStaleSatisfied(nodes []*opNode) {
	for changed := true; changed; {
		changed = false
		for _, n := range nodes {
			if !n.satisfied {
				continue
			}
			for _, d := range n.deps {
				if d.satisfied {
					continue
				}
				n.satisfied = false
				n.outcome = opOutcomeUnknown
				changed = true
				break
			}
		}
	}
}

// isDeferred returns true when err references a missing resource that an
// upstream step will provide once applied.
func (s *scheduler) isDeferred(err error) bool {
	if len(s.provided) == 0 {
		return false
	}
	var d diagnostic.Deferrable
	if !errors.As(err, &d) {
		return false
	}
	deferred := d.DeferredResource()
	if s.provided[deferred] {
		return true
	}
	// A provided path like /foo/bar implies /foo will also exist
	// (MkdirAll semantics), so check if any provided path is a descendant.
	if deferred.Kind == spec.ResourcePath {
		for pp := range s.provided {
			if pp.Kind == spec.ResourcePath && strings.HasPrefix(pp.Name, deferred.Name+"/") {
				return true
			}
		}
	}
	return false
}

// dirStepPaths returns the paths created by dir steps among steps, in
// declaration order. Other steps also provide path resources (copy dest
// files, template dest files), so the kind filter is what makes this
// list "dir steps" rather than "path providers".
func dirStepPaths(steps []spec.Step) []string {
	var paths []string
	for _, act := range steps {
		if act.Kind() != (dir.Dir{}).Kind() {
			continue
		}
		if p, ok := act.(spec.StepProvides); ok {
			for _, r := range p.Provides() {
				if r.Kind == spec.ResourcePath {
					paths = append(paths, r.Name)
				}
			}
		}
	}
	return paths
}

// withDirSteps stamps the deploy's dir steps onto err when err is a
// missing-destination-directory error that wants them (diagnostic.DirStepHint).
// No dir steps - or a non-hint error - passes err through unchanged, so
// the error renders its generic fallback hint.
func (s *scheduler) withDirSteps(err error) error {
	if len(s.dirSteps) == 0 {
		return err
	}
	if hinted, ok := errors.AsType[diagnostic.DirStepHint](err); ok {
		return hinted.WithDirSteps(s.dirSteps)
	}
	return err
}

func (s *scheduler) initPending(nodes []*opNode) {
	for _, n := range nodes {
		n.pending = 0
	}

	for _, n := range nodes {
		if n.satisfied {
			continue
		}

		for _, d := range n.dependents {
			if !d.satisfied {
				d.pending++
			}
		}
	}
}

func (e *Engine) ExecutePlan(ctx diagnostic.Ctx, plan spec.Plan) (result.Execution, error) {
	rep, err := e.executePlan(ctx, plan)
	if err != nil {
		return rep, panicIfNotAbortError(err)
	}
	return rep, nil
}

func (e *Engine) CheckPlan(ctx diagnostic.Ctx, plan spec.Plan) (result.Execution, map[spec.Resource]bool, error) {
	rep, pp, err := e.checkPlan(ctx, plan)
	if err != nil {
		return rep, pp, panicIfNotAbortError(err)
	}
	return rep, pp, nil
}

func (e *Engine) checkPlan(ctx diagnostic.Ctx, plan spec.Plan) (result.Execution, map[spec.Resource]bool, error) {
	nodes := buildStepGraph(plan.Deploy.Steps)
	initStepPending(nodes)
	dirSteps := dirStepPaths(plan.Deploy.Steps)

	rep := result.Execution{
		Steps: make([]result.StepReport, len(nodes)),
	}

	outputs := newStepOutputs()

	var mu sync.Mutex
	provided := map[spec.Resource]bool{}
	grp, gctx := errgroup.WithContext(ctx)

	var scheduleNode func(n *stepNode)
	scheduleNode = func(n *stepNode) {
		// Snapshot provided resources for this step under the lock
		snap := maps.Clone(provided)

		grp.Go(func() error {
			if err := gctx.Err(); err != nil {
				return err
			}

			// Resolve ref() markers before check (output available
			// from already-checked upstream steps).
			if r, ok := n.step.(refResolvable); ok {
				if err := r.ResolveRefs(buildRefResolver(outputs, true)); err != nil {
					emitStepDiagnostic(ctx, n.idx, n.step.Kind(), n.step.Desc(), err)
					abortErr := AbortError{Causes: []error{err}}
					mu.Lock()
					defer mu.Unlock()
					rep.Err = abortErr
					return abortErr
				}
			}

			stepRep, err := e.checkStep(ctx.With(gctx), n.idx, n.step, snap, dirSteps)

			mu.Lock()
			defer mu.Unlock()

			rep.Steps[n.idx] = stepRep

			// Capture step output for downstream refs.
			captureStepOutput(n.step, stepRep, outputs)

			if err != nil {
				rep.Err = err
				return err
			}

			// If this step would change something, add its provided
			// resources to the set for downstream steps.
			if stepRep.Summary.WouldChange > 0 {
				if p, ok := n.step.(spec.StepProvides); ok {
					for _, key := range p.Provides() {
						provided[key] = true
					}
				}
			}

			// Unblock steps that were waiting for this one
			for _, waiter := range n.requiredBy {
				waiter.pending--
				if waiter.pending == 0 {
					scheduleNode(waiter)
				}
			}

			return nil
		})
	}

	mu.Lock()
	for _, n := range nodes {
		if n.pending == 0 {
			scheduleNode(n)
		}
	}
	mu.Unlock()

	err := grp.Wait()
	if err != nil {
		rep.Err = err
	}

	return rep, provided, err
}

func (e *Engine) checkStep(
	ctx diagnostic.Ctx,
	idx int,
	act spec.Step,
	provided map[spec.Resource]bool,
	dirSteps []string,
) (result.StepReport, error) {
	return e.runCheckStep(ctx, idx, act, provided, dirSteps, "")
}

func (e *Engine) runCheckStep(
	ctx diagnostic.Ctx,
	idx int,
	act spec.Step,
	provided map[spec.Resource]bool,
	dirSteps []string,
	hookID string,
) (result.StepReport, error) {
	nodes, planErr := buildPlan(act.Ops())
	if planErr != nil {
		return result.StepReport{}, planErr
	}

	s := &scheduler{
		ctl:       e.ctl,
		tgt:       e.tgt,
		deploy:    e.deploy,
		actIdx:    idx,
		actKind:   act.Kind(),
		actDesc:   act.Desc(),
		hookID:    hookID,
		checkOnly: true,
		provided:  provided,
		dirSteps:  dirSteps,
	}
	grp, gctx := errgroup.WithContext(ctx)
	s.grp = grp
	s.ctx = ctx.With(gctx)

	s.emitBegin()
	checkErr := s.runChecks(nodes)

	// Unlike executeStep, we do NOT run the execution phase
	// Mark unsatisfied ops as OpWouldChange
	for _, n := range nodes {
		if n.outcome == opOutcomeUnknown {
			if checkErr != nil {
				n.outcome = result.OpAborted
				n.err = checkErr
			} else if !n.satisfied {
				n.outcome = result.OpWouldChange
			}
		}
	}

	// Enforce invariant: every op MUST have an outcome
	for _, n := range nodes {
		if n.outcome == opOutcomeUnknown {
			panic(errs.BUG("op left without outcome"))
		}
	}

	var err error
	if checkErr != nil {
		impact, consumed := emitStepDiagnostic(ctx, idx, act.Kind(), act.Desc(), checkErr)
		switch {
		case impact.ShouldAbort():
			err = AbortError{Causes: []error{checkErr}}
		case consumed:
			// Diagnostic emitted but didn't request a hard abort; ops
			// nonetheless landed in OpAborted state. Surface a non-nil
			// error so downstream steps don't run against a broken
			// upstream (#330).
			err = StepAbortedError{Cause: checkErr}
		default:
			// Raw error that never went through the diagnostic pipeline -
			// pass through so panicIfNotAbortError raises a BUG panic.
			err = checkErr
		}
	}

	rep := buildStepReport(act, nodes)
	s.emitResult(rep.Summary, opDisplayIDs(rep))
	return rep, err
}

func (e *Engine) executePlan(ctx diagnostic.Ctx, plan spec.Plan) (result.Execution, error) {
	nodes := buildStepGraph(plan.Deploy.Steps)
	initStepPending(nodes)
	dirSteps := dirStepPaths(plan.Deploy.Steps)

	rep := result.Execution{
		Steps: make([]result.StepReport, len(nodes)),
	}

	outputs := newStepOutputs()

	var mu sync.Mutex
	grp, gctx := errgroup.WithContext(ctx)

	var scheduleNode func(n *stepNode)
	scheduleNode = func(n *stepNode) {
		grp.Go(func() error {
			if err := gctx.Err(); err != nil {
				return err
			}

			// Resolve ref() markers before execution.
			if r, ok := n.step.(refResolvable); ok {
				if err := r.ResolveRefs(buildRefResolver(outputs, false)); err != nil {
					emitStepDiagnostic(ctx, n.idx, n.step.Kind(), n.step.Desc(), err)
					abortErr := AbortError{Causes: []error{err}}
					mu.Lock()
					defer mu.Unlock()
					rep.Err = abortErr
					return abortErr
				}
			}

			stepRep, err := e.executeStep(ctx.With(gctx), n.idx, n.step, dirSteps)

			mu.Lock()
			defer mu.Unlock()

			rep.Steps[n.idx] = stepRep

			// Capture step output for downstream refs.
			captureStepOutput(n.step, stepRep, outputs)

			if err != nil {
				rep.Err = err
				return err
			}

			// Unblock steps that were waiting for this one
			for _, waiter := range n.requiredBy {
				waiter.pending--
				if waiter.pending == 0 {
					scheduleNode(waiter)
				}
			}

			return nil
		})
	}

	mu.Lock()
	for _, n := range nodes {
		if n.pending == 0 {
			scheduleNode(n)
		}
	}
	mu.Unlock()

	err := grp.Wait()
	if err != nil {
		rep.Err = err
	}

	return rep, err
}

// captureStepOutput stores a step's settled state in the output registry
// if the step has a step ID and any of its ops implement OutputProvider.
func captureStepOutput(act spec.Step, report result.StepReport, outputs *stepOutputs) {
	id, ok := act.(stepIdentifier)
	if !ok {
		return
	}
	for _, opReport := range report.Ops {
		if provider, ok := opReport.Op.(spec.OpOutput); ok {
			if out := provider.Output(); out != nil {
				outputs.Store(id.StepID(), out)
				return
			}
		}
	}
}

func (e *Engine) executeStep(ctx diagnostic.Ctx, idx int, act spec.Step, dirSteps []string) (result.StepReport, error) {
	rep, err := e.runStep(ctx, idx, act, dirSteps, "")
	if err != nil {
		return rep, err
	}
	return rep, nil
}

func (e *Engine) runStep(
	ctx diagnostic.Ctx,
	idx int,
	act spec.Step,
	dirSteps []string,
	hookID string,
) (result.StepReport, error) {
	nodes, planErr := buildPlan(act.Ops())
	if planErr != nil {
		return result.StepReport{}, planErr
	}

	s := &scheduler{
		ctl:      e.ctl,
		tgt:      e.tgt,
		deploy:   e.deploy,
		actIdx:   idx,
		actKind:  act.Kind(),
		actDesc:  act.Desc(),
		hookID:   hookID,
		dirSteps: dirSteps,
	}
	grp, gctx := errgroup.WithContext(ctx)
	s.grp = grp
	s.ctx = ctx.With(gctx)

	s.emitBegin()
	checkErr := s.runChecks(nodes)

	var execErr error
	if checkErr == nil {
		s.initPending(nodes)

		// Hold lock while reading node state to avoid race with goroutines
		// decrementing pending counts
		s.mu.Lock()
		for _, n := range nodes {
			if !n.satisfied && n.pending == 0 {
				s.schedule(n)
			}
		}
		s.mu.Unlock()

		execErr = s.grp.Wait()
	}

	// First error wins
	err := cmp.Or(checkErr, execErr)
	if err != nil {
		for _, n := range nodes {
			if n.outcome == opOutcomeUnknown {
				n.outcome = result.OpAborted
				n.err = err
			}
		}
	}
	// Enforce invariant: every op MUST have an outcome
	for _, n := range nodes {
		if n.outcome == opOutcomeUnknown {
			panic(errs.BUG("op left without outcome"))
		}
	}

	if err != nil {
		impact, consumed := emitStepDiagnostic(ctx, idx, act.Kind(), act.Desc(), err)
		switch {
		case impact.ShouldAbort():
			err = AbortError{Causes: []error{err}}
		case consumed:
			// Diagnostic emitted but didn't request a hard abort; ops
			// nonetheless landed in OpAborted state. Surface a non-nil
			// error so downstream steps don't run against a broken
			// upstream (#330).
			err = StepAbortedError{Cause: err}
		default:
			// Raw error that never went through the diagnostic pipeline -
			// pass through so panicIfNotAbortError raises a BUG panic.
		}
	}

	rep := buildStepReport(act, nodes)
	s.emitResult(rep.Summary, opDisplayIDs(rep))
	return rep, err
}

func buildStepReport(act spec.Step, nodes []*opNode) result.StepReport {
	var rep result.StepReport
	rep.Step = act

	for _, n := range nodes {
		or := result.OpReport{
			Op:      n.op,
			Outcome: n.outcome,
			Result:  n.result,
			Err:     n.err,
		}
		validateOpReport(or)
		rep.Ops = append(rep.Ops, or)

		rep.Summary.Total++

		switch n.outcome {
		case result.OpSucceeded:
			rep.Summary.Succeeded++
			if n.result != nil && n.result.Changed {
				rep.Summary.Changed++
			}
		case result.OpFailed:
			rep.Summary.Failed++
		case result.OpAborted:
			rep.Summary.Aborted++
		case result.OpSkipped:
			rep.Summary.Skipped++
		case result.OpWouldChange:
			rep.Summary.WouldChange++
		}
	}

	return rep
}

func buildPlan(ops []spec.Op) ([]*opNode, error) {
	// Plan order in, plan order out: the node list keeps the order the StepKind
	// declared its ops in, so reports and events are deterministic run to run.
	// The map is only a dependency-lookup index.
	byOp := make(map[spec.Op]*opNode, len(ops))
	nodes := make([]*opNode, 0, len(ops))

	for _, op := range ops {
		if _, dup := byOp[op]; dup {
			panic(errs.BUG("op %p listed twice in step plan (StepKind implementation error)", op))
		}
		n := &opNode{
			op: op,
			// explicit invariants
			outcome: opOutcomeUnknown,
			result:  nil,
			err:     nil,
		}
		byOp[op] = n
		nodes = append(nodes, n)
	}

	for _, n := range nodes {
		for _, dep := range n.op.DependsOn() {
			dn, ok := byOp[dep]
			if !ok {
				panic(errs.BUG(
					"op %p depends on unknown op %p (StepKind implementation error)",
					n.op, dep,
				))
			}

			n.deps = append(n.deps, dn)
			dn.dependents = append(dn.dependents, n)
			n.indegree++
		}
	}

	tmp := make(map[*opNode]int)
	for _, n := range nodes {
		tmp[n] = n.indegree
	}

	var queue []*opNode
	for _, n := range nodes {
		if tmp[n] == 0 {
			queue = append(queue, n)
		}
	}

	visited := 0
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		visited++

		for _, d := range n.dependents {
			tmp[d]--
			if tmp[d] == 0 {
				queue = append(queue, d)
			}
		}
	}

	if visited != len(nodes) {
		panic(errs.BUG("cycle detected in op graph (StepKind implementation error)"))
	}

	for _, n := range nodes {
		n.pending = n.indegree
	}

	return nodes, nil
}
