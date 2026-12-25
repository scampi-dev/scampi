// SPDX-License-Identifier: GPL-3.0-only

package symlink

import (
	"fmt"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
)

type LinkDirMissingError struct {
	Path string
	Span spec.Span
	Err  error
}

func (e LinkDirMissingError) Error() string {
	return fmt.Sprintf("link directory %q does not exist", e.Path)
}

func (e LinkDirMissingError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeLinkDirMissing,
			Text: `link directory "{{.Path}}" does not exist`,
			Hint: `add dir(path="{{.Path}}") to your deploy steps before this symlink`,
			Help: "the symlink step does not create directories automatically",
			Data: e,
			Span: &e.Span,
		},
	}
}

func (e LinkDirMissingError) DeferredResource() spec.Resource {
	return spec.PathResource(e.Path)
}

type LinkDirNotEmptyError struct {
	Path string
	Span spec.Span
}

func (e LinkDirNotEmptyError) Error() string {
	return fmt.Sprintf("%q is a directory that is not empty", e.Path)
}

func (e LinkDirNotEmptyError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeLinkDirNotEmpty,
			Text: `"{{.Path}}" is a directory that is not empty`,
			Hint: `move or remove "{{.Path}}", or choose a different link path`,
			Data: e,
			Span: &e.Span,
		},
	}
}

type LinkReadError struct {
	Path string
	Span spec.Span
	Err  error
}

func (e LinkReadError) Error() string {
	return fmt.Sprintf("cannot read link %q: %v", e.Path, e.Err)
}

func (e LinkReadError) Unwrap() error {
	return e.Err
}

func (e LinkReadError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeLinkRead,
			Text: `cannot read link "{{.Path}}"`,
			Hint: `verify the parent directory of "{{.Path}}" exists and scampi has read permission on it`,
			Help: `{{.Err}}`,
			Data: e,
			Span: &e.Span,
		},
	}
}
