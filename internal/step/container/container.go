// SPDX-License-Identifier: GPL-3.0-only

package container

import (
	"strings"

	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/step/sharedop"
	"scampi.dev/scampi/internal/target"
)

// State represents the desired container state.
type State uint8

const (
	StateRunning State = iota + 1
	StateStopped
	StateAbsent
)

const (
	stateRunning = "running"
	stateStopped = "stopped"
	stateAbsent  = "absent"
)

const (
	restartAlways        = "always"
	restartOnFailure     = "on-failure"
	restartUnlessStopped = "unless-stopped"
	restartNo            = "no"
)

func (s State) String() string {
	switch s {
	case StateRunning:
		return stateRunning
	case StateStopped:
		return stateStopped
	case StateAbsent:
		return stateAbsent
	default:
		return "unknown"
	}
}

// parseRestart maps enum variant spellings (underscores - scampi
// identifiers can't contain hyphens) to the hyphenated docker restart
// policy values.
func parseRestart(s string) string {
	switch s {
	case "always":
		return restartAlways
	case "on_failure":
		return restartOnFailure
	case "unless_stopped":
		return restartUnlessStopped
	case "no":
		return restartNo
	default:
		return s
	}
}

func parseState(s string) State {
	switch s {
	case stateRunning:
		return StateRunning
	case stateStopped:
		return StateStopped
	case stateAbsent:
		return StateAbsent
	default:
		panic(errs.BUG("invalid container state %q - should have been caught by validate", s))
	}
}

type (
	Instance       struct{}
	InstanceConfig struct {
		Desc    string
		Name    string
		Image   string
		State   string
		Restart string
		Ports   []target.Port
		Env     map[string]string
		Mounts  []target.Mount
		Args    []string
		Labels  map[string]string

		Healthcheck *target.Healthcheck
		Provides    []string
		Requires    []string
	}
	instanceStep struct {
		desc        string
		name        string
		image       string
		state       State
		restart     string
		ports       []target.Port
		env         map[string]string
		mounts      []target.Mount
		args        []string
		labels      map[string]string
		healthcheck *target.Healthcheck
		step        spec.DeclaredStep
	}
)

func (Instance) Kind() string   { return "container.instance" }
func (Instance) NewConfig() any { return &InstanceConfig{} }

func (c *InstanceConfig) Resources() (provides, requires []string) {
	return c.Provides, c.Requires
}

func (Instance) Plan(step spec.DeclaredStep) (spec.Step, error) {
	cfg, ok := step.Config.(*InstanceConfig)
	if !ok {
		return nil, errs.BUG("expected %T got %T", &InstanceConfig{}, step.Config)
	}

	if err := cfg.validate(step); err != nil {
		return nil, err
	}

	return &instanceStep{
		desc:        cfg.Desc,
		name:        cfg.Name,
		image:       cfg.Image,
		state:       parseState(cfg.State),
		restart:     parseRestart(cfg.Restart),
		ports:       cfg.Ports,
		env:         cfg.Env,
		mounts:      cfg.Mounts,
		args:        cfg.Args,
		labels:      cfg.Labels,
		healthcheck: cfg.Healthcheck,
		step:        step,
	}, nil
}

func (c *InstanceConfig) validate(step spec.DeclaredStep) error {
	// State and Restart are typed enums in the stub - lang/check
	// rejects non-variant values, so we don't need a runtime
	// switch-default to catch them.

	if c.State != stateAbsent && c.Image == "" {
		return EmptyImageError{
			Span: step.Span,
		}
	}

	for _, m := range c.Mounts {
		if m.Source == "" || m.Target == "" {
			return InvalidMountError{
				Got:    m.String(),
				Reason: `must be "host:container" or "host:container:ro"`,
				Span:   step.Fields["mounts"].Value,
			}
		}
		if m.Source[0] != '/' {
			return InvalidMountError{
				Got:    m.String(),
				Reason: "host path must be absolute",
				Span:   step.Fields["mounts"].Value,
			}
		}
		if m.Target[0] != '/' {
			return InvalidMountError{
				Got:    m.String(),
				Reason: "container path must be absolute",
				Span:   step.Fields["mounts"].Value,
			}
		}
	}

	for k := range c.Labels {
		if k == "" {
			return InvalidLabelError{
				Key:    k,
				Reason: "label key must not be empty",
				Span:   step.Fields["labels"].Value,
			}
		}
		if strings.ContainsAny(k, " \t") {
			return InvalidLabelError{
				Key:    k,
				Reason: "label key must not contain whitespace",
				Span:   step.Fields["labels"].Value,
			}
		}
	}

	return nil
}

func (a *instanceStep) Desc() string { return a.desc }
func (a *instanceStep) Kind() string { return "container.instance" }

// JoinsPredecessors marks the instance as a one-way fence: the image, mounts
// and config files above it must exist first, but nothing after it waits for
// the container to be up.
func (a *instanceStep) JoinsPredecessors() {}

func (a *instanceStep) Provides() []spec.Resource {
	p, _ := sharedop.DeclaredResources(a.step.Config)
	return p
}

func (a *instanceStep) Requires() []spec.Resource {
	_, r := sharedop.DeclaredResources(a.step.Config)
	for _, m := range a.mounts {
		r = append(r, spec.PathResource(m.Source))
	}
	return r
}

func (a *instanceStep) Ops() []spec.Op {
	op := &ensureContainerOp{
		name:        a.name,
		image:       a.image,
		state:       a.state,
		restart:     a.restart,
		ports:       a.ports,
		env:         a.env,
		mounts:      a.mounts,
		args:        a.args,
		labels:      a.labels,
		healthcheck: a.healthcheck,
		step:        a.step,
	}
	op.SetStep(a)
	return []spec.Op{op}
}
