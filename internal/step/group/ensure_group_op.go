// SPDX-License-Identifier: GPL-3.0-only

package group

import (
	"context"
	"strconv"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/step/sharedop"
	"scampi.dev/scampi/internal/target"
)

const ensureGroupID = "ensure_group"

type ensureGroupOp struct {
	sharedop.BaseOp
	name     string
	gid      int
	system   bool
	nameSpan spec.Span
}

func (op *ensureGroupOp) Check(
	ctx context.Context,
	_ controller.Controller,
	tgt target.Target,
) (spec.CheckResult, []spec.DriftDetail, error) {
	gm := target.Must[target.GroupManager](ensureGroupID, tgt)

	exists, err := gm.GroupExists(ctx, op.name)
	if err != nil {
		return spec.CheckUnsatisfied, nil, err
	}

	if !exists {
		return spec.CheckUnsatisfied, []spec.DriftDetail{{
			Field:   "state",
			Desired: "present",
		}}, nil
	}

	// Existence is not convergence: a group sitting there with the wrong
	// gid reports satisfied forever, and later chown-by-gid steps act on
	// the wrong id. gid 0 means the user declared nothing, so there is
	// nothing to reconcile.
	if op.gid == 0 {
		return spec.CheckSatisfied, nil, nil
	}
	info, err := gm.GetGroup(ctx, op.name)
	if err != nil {
		return spec.CheckUnsatisfied, nil, err
	}
	if info.GID != op.gid {
		return spec.CheckUnsatisfied, []spec.DriftDetail{{
			Field:   "gid",
			Current: strconv.Itoa(info.GID),
			Desired: strconv.Itoa(op.gid),
		}}, nil
	}

	return spec.CheckSatisfied, nil, nil
}

func (op *ensureGroupOp) Execute(
	ctx context.Context,
	_ controller.Controller,
	tgt target.Target,
) (spec.Result, error) {
	gm := target.Must[target.GroupManager](ensureGroupID, tgt)

	exists, err := gm.GroupExists(ctx, op.name)
	if err != nil {
		return spec.Result{}, err
	}

	info := target.GroupInfo{
		Name:   op.name,
		GID:    op.gid,
		System: op.system,
	}

	if exists {
		if op.gid == 0 {
			return spec.Result{Changed: false}, nil
		}
		current, err := gm.GetGroup(ctx, op.name)
		if err != nil {
			return spec.Result{}, err
		}
		if current.GID == op.gid {
			return spec.Result{Changed: false}, nil
		}
		if err := gm.ModifyGroup(ctx, info); err != nil {
			return spec.Result{}, GroupModifyError{
				Name: op.name,
				Err:  err,
				Span: op.nameSpan,
			}
		}
		return spec.Result{Changed: true}, nil
	}

	if err := gm.CreateGroup(ctx, info); err != nil {
		return spec.Result{}, GroupCreateError{
			Name: op.name,
			Err:  err,
			Span: op.nameSpan,
		}
	}

	return spec.Result{Changed: true}, nil
}

func (ensureGroupOp) RequiredCapabilities() capability.Capability {
	return capability.Group
}

func (op *ensureGroupOp) Describe() spec.PlanLine {
	return spec.PlanLine{
		ID:   ensureGroupID,
		Text: `ensure group "{{.Name}}" is present`,
		Data: struct {
			Name string
		}{
			Name: op.name,
		},
	}
}

func (op *ensureGroupOp) Inspect() []spec.InspectField {
	fields := []spec.InspectField{
		{Label: "name", Value: op.name},
	}
	if op.gid > 0 {
		fields = append(fields, spec.InspectField{Label: "gid", Value: strconv.Itoa(op.gid)})
	}
	if op.system {
		fields = append(fields, spec.InspectField{Label: "system", Value: "true"})
	}
	return fields
}
