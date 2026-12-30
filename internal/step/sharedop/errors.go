// SPDX-License-Identifier: GPL-3.0-only

package sharedop

import (
	"errors"
	"fmt"
	"path"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

type UnknownUserError struct {
	User string
	Span spec.Span
	Err  error
}

func (e UnknownUserError) Error() string {
	return fmt.Sprintf("unknown user %q: %v", e.User, e.Err)
}

func (e UnknownUserError) Unwrap() error {
	return e.Err
}

func (e UnknownUserError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeUnknownUser,
			Text: `unknown user "{{.User}}"`,
			Hint: `create user "{{.User}}" with useradd or adduser before setting file owner`,
			Data: e,
			Span: &e.Span,
		},
	}
}

func (e UnknownUserError) DeferredResource() spec.Resource {
	return spec.UserResource(e.User)
}

type UnknownGroupError struct {
	Group string
	Span  spec.Span
	Err   error
}

func (e UnknownGroupError) Error() string {
	return fmt.Sprintf("unknown group %q: %v", e.Group, e.Err)
}

func (e UnknownGroupError) Unwrap() error {
	return e.Err
}

func (e UnknownGroupError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeUnknownGroup,
			Text: `unknown group "{{.Group}}"`,
			Hint: `create group "{{.Group}}" with groupadd or addgroup before setting file owner`,
			Data: e,
			Span: &e.Span,
		},
	}
}

func (e UnknownGroupError) DeferredResource() spec.Resource {
	return spec.GroupResource(e.Group)
}

type PermissionDeniedError struct {
	Operation string
	Span      spec.Span
	Err       error
}

func (e PermissionDeniedError) Error() string {
	return fmt.Sprintf("%q: %v", e.Operation, e.Err)
}

func (e PermissionDeniedError) Unwrap() error {
	return e.Err
}

func (e PermissionDeniedError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodePermissionDenied,
			Text: `permission denied for operation "{{.Operation}}"`,
			Hint: "run as root, or configure passwordless sudo/doas for the target user",
			Data: e,
			Span: &e.Span,
		},
	}
}

// EscalationFailedError wraps a target.EscalationError with diagnostic metadata.
type EscalationFailedError struct {
	target.EscalationError
}

func (e EscalationFailedError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeEscalationFailed,
			Text: `{{.Tool}} {{.Op}} {{.Path}}: exit {{.ExitCode}}`,
			Hint: "the target user may lack passwordless sudo/doas",
			Help: "{{.Stderr}}",
			Data: e.EscalationError,
		},
	}
}

// EscalationMissingError wraps a target.NoEscalationError with diagnostic metadata.
type EscalationMissingError struct {
	target.NoEscalationError
}

func (e EscalationMissingError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeEscalationMissing,
			Text: `{{.Op}} {{.Path}}: no escalation tool found`,
			Hint: "install sudo or doas on the target, or run as root",
			Data: e.NoEscalationError,
		},
	}
}

// StagingFailedError wraps a target.StagingError with diagnostic metadata.
type StagingFailedError struct {
	target.StagingError
}

func (e StagingFailedError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeStagingFailed,
			Text: `failed to stage temp file for "{{.Path}}"`,
			Hint: "ensure /tmp is writable on the target",
			Data: e.StagingError,
		},
	}
}

// DiagnoseTargetError wraps known target-layer errors in diagnostic types.
// Returns the original error unchanged if not a recognized target error.
func DiagnoseTargetError(err error) error {
	if noEsc, ok := errors.AsType[target.NoEscalationError](err); ok {
		return EscalationMissingError{NoEscalationError: noEsc}
	}
	if escErr, ok := errors.AsType[target.EscalationError](err); ok {
		return EscalationFailedError{EscalationError: escErr}
	}
	if stagErr, ok := errors.AsType[target.StagingError](err); ok {
		return StagingFailedError{StagingError: stagErr}
	}
	return err
}

// DestDirMissingHint is the shared diagnostic hint template used by copy and
// template missing-destination-directory errors.
const DestDirMissingHint = `{{if .DirStepExists}}a dir step creates "{{.Path}}" in this deploy, ` +
	`but it has not run yet; add a requires dependency or order the dir step first` +
	`{{else if .DirSteps}}no dir step creates "{{.Path}}"` + "\n" +
	`dir steps in this deploy:{{range .DirSteps}}` + "\n" +
	`  - dir(path="{{.}}"){{end}}` +
	`{{else}}create the destination directory before running this step{{end}}`

// FilterDirStepHints splits dirSteps into other dir paths (excluding target)
// and whether a dir step in the deploy already creates target itself.
func FilterDirStepHints(target string, dirSteps []string) (others []string, exists bool) {
	cleanTarget := path.Clean(target)
	for _, d := range dirSteps {
		if path.Clean(d) == cleanTarget {
			exists = true
			continue
		}
		others = append(others, d)
	}
	return others, exists
}
