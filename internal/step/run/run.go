// SPDX-License-Identifier: GPL-3.0-only

package run

import (
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/step/sharedop"
)

type (
	Run       struct{}
	RunConfig struct {
		Desc     string
		Apply    string
		Check    string
		Always   bool
		Env      map[string]string
		Ready    spec.ReadyRef
		Provides []string
		Requires []string
	}
	runStep struct {
		desc   string
		apply  string
		check  string
		always bool
		env    map[string]string
		ready  spec.ReadyRef
		step   spec.DeclaredStep
	}
)

func (Run) Kind() string   { return "run" }
func (Run) NewConfig() any { return &RunConfig{} }

func (c *RunConfig) Resources() (provides, requires []string) {
	return c.Provides, c.Requires
}

func (Run) Plan(step spec.DeclaredStep) (spec.Step, error) {
	cfg, ok := step.Config.(*RunConfig)
	if !ok {
		return nil, errs.BUG("expected %T got %T", &RunConfig{}, step.Config)
	}

	if err := cfg.Validate(step); err != nil {
		return nil, err
	}

	return &runStep{
		desc:   cfg.Desc,
		apply:  cfg.Apply,
		check:  cfg.Check,
		always: cfg.Always,
		env:    cfg.Env,
		ready:  cfg.Ready,
		step:   step,
	}, nil
}

func (c *RunConfig) Validate(step spec.DeclaredStep) error {
	if c.Check != "" && c.Always {
		return CheckAlwaysConflictError{
			Span: step.Span,
		}
	}
	if c.Check == "" && !c.Always {
		return MissingCheckOrAlwaysError{
			Span: step.Span,
		}
	}
	return nil
}

func (a *runStep) Desc() string { return a.desc }
func (a *runStep) Kind() string { return "run" }

// No join: an arbitrary command can touch arbitrary state in either
// direction, so run stays a full fence unless the user says what it touches.
func (a *runStep) Provides() []spec.Resource {
	p, _ := sharedop.DeclaredResources(a.step.Config)
	return p
}

func (a *runStep) Requires() []spec.Resource {
	_, r := sharedop.DeclaredResources(a.step.Config)
	return r
}

func (a *runStep) Ops() []spec.Op {
	op := &runOp{
		apply:  a.apply,
		check:  a.check,
		always: a.always,
		env:    a.env,
	}
	op.SetStep(a)

	// The gate depends on the command, so a run that starts something is not
	// finished until that thing serves.
	if gate := sharedop.NewReadyOp(a.ready, a.step.Fields["ready"].Value, a, op); gate != nil {
		return []spec.Op{op, gate}
	}
	return []spec.Op{op}
}
