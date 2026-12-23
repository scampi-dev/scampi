// SPDX-License-Identifier: GPL-3.0-only

package service

import (
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/step/sharedop"
)

// State represents the desired service state.
type State uint8

const (
	StateRunning State = iota + 1
	StateStopped
	StateRestarted
	StateReloaded
)

const (
	stateRunning   = "running"
	stateStopped   = "stopped"
	stateRestarted = "restarted"
	stateReloaded  = "reloaded"
)

func (s State) String() string {
	switch s {
	case StateRunning:
		return stateRunning
	case StateStopped:
		return stateStopped
	case StateRestarted:
		return stateRestarted
	case StateReloaded:
		return stateReloaded
	default:
		return "unknown"
	}
}

func parseState(s string) State {
	switch s {
	case stateRunning:
		return StateRunning
	case stateStopped:
		return StateStopped
	case stateRestarted:
		return StateRestarted
	case stateReloaded:
		return StateReloaded
	default:
		panic(errs.BUG("invalid service state %q - should have been caught by Validate", s))
	}
}

type (
	Service       struct{}
	ServiceConfig struct {
		Desc     string
		Name     string
		State    string
		Enabled  bool
		Ready    spec.ReadyRef
		Provides []string
		Requires []string
	}
	serviceStep struct {
		desc    string
		name    string
		state   State
		enabled bool
		ready   spec.ReadyRef
		step    spec.DeclaredStep
	}
)

func (Service) Kind() string   { return "service" }
func (Service) NewConfig() any { return &ServiceConfig{} }

func (c *ServiceConfig) Resources() (provides, requires []string) {
	return c.Provides, c.Requires
}

func (s Service) Plan(step spec.DeclaredStep) (spec.Step, error) {
	cfg, ok := step.Config.(*ServiceConfig)
	if !ok {
		return nil, errs.BUG("expected %T got %T", &ServiceConfig{}, step.Config)
	}

	return &serviceStep{
		desc:    cfg.Desc,
		name:    cfg.Name,
		state:   parseState(cfg.State),
		enabled: cfg.Enabled,
		ready:   cfg.Ready,
		step:    step,
	}, nil
}

func (a *serviceStep) Desc() string { return a.desc }
func (a *serviceStep) Kind() string { return "service" }

// JoinsPredecessors marks service as a one-way fence: starting something
// needs the packages and config files above it to be in place, but nothing
// after it has to wait for the process to come up.
func (a *serviceStep) JoinsPredecessors() {}

func (a *serviceStep) Provides() []spec.Resource {
	p, _ := sharedop.DeclaredResources(a.step.Config)
	return p
}

func (a *serviceStep) Requires() []spec.Resource {
	_, r := sharedop.DeclaredResources(a.step.Config)
	return r
}

// gated appends the readiness op, depending on the ops that precede it, so a
// step is not finished until what it started is serving. Returns ops unchanged
// when no gate was declared.
func (a *serviceStep) gated(ops []spec.Op) []spec.Op {
	gate := sharedop.NewReadyOp(a.ready, a.step.Fields["ready"].Value, a, ops...)
	if gate == nil {
		return ops
	}
	return append(ops, gate)
}

func (a *serviceStep) Ops() []spec.Op {
	switch a.state {
	case StateRestarted:
		op := &restartOp{
			name:     a.name,
			nameSpan: a.step.Fields["name"].Value,
		}
		op.SetStep(a)
		return a.gated([]spec.Op{op})

	case StateReloaded:
		op := &reloadOp{
			name:     a.name,
			nameSpan: a.step.Fields["name"].Value,
		}
		op.SetStep(a)
		return a.gated([]spec.Op{op})

	default:
		activeOp := &ensureActiveOp{
			name:     a.name,
			state:    a.state,
			nameSpan: a.step.Fields["name"].Value,
		}
		activeOp.SetStep(a)

		enabledOp := &ensureEnabledOp{
			name:     a.name,
			enabled:  a.enabled,
			nameSpan: a.step.Fields["name"].Value,
		}
		enabledOp.SetStep(a)

		return a.gated([]spec.Op{activeOp, enabledOp})
	}
}
