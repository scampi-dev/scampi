// SPDX-License-Identifier: GPL-3.0-only

package template

import (
	"fmt"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/step/sharedop"
)

type EnvKeyNotInValuesError struct {
	EnvVar string
	Key    string
	Span   spec.Span
}

func (e EnvKeyNotInValuesError) Error() string {
	return fmt.Sprintf("env var %q maps to key %q which is not defined in values", e.EnvVar, e.Key)
}

func (e EnvKeyNotInValuesError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeEnvKeyNotInValues,
			Text: `env var "{{.EnvVar}}" maps to key "{{.Key}}" which is not defined in values`,
			Hint: "add the key to data.values or remove the env mapping",
			Help: "all env mappings must reference keys that exist in data.values",
			Data: e,
			Span: &e.Span,
		},
	}
}

type TemplateSourceMissingError struct {
	Path string
	Span spec.Span
	Err  error
}

func (e TemplateSourceMissingError) Error() string {
	return fmt.Sprintf("template source %q does not exist", e.Path)
}

func (e TemplateSourceMissingError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeSourceMissing,
			Text: `template source "{{.Path}}" does not exist`,
			Hint: `add "{{.Path}}" to the source tree, or fix the path passed to posix.file(...)`,
			Help: "the template step cannot proceed without a readable source file",
			Data: e,
			Span: &e.Span,
		},
	}
}

type TemplateParseError struct {
	Err  error
	Span spec.Span
}

func (e TemplateParseError) Error() string {
	return fmt.Sprintf("template parse error: %v", e.Err)
}

func (e TemplateParseError) Unwrap() error {
	return e.Err
}

func (e TemplateParseError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeParse,
			Text: "template parse error: {{.Err}}",
			Hint: "check for unclosed braces, missing closing delimiters, or malformed variable names",
			Help: "templates use Go text/template syntax: https://pkg.go.dev/text/template",
			Data: e,
			Span: &e.Span,
		},
	}
}

type TemplateExecError struct {
	Err  error
	Span spec.Span
}

func (e TemplateExecError) Error() string {
	return fmt.Sprintf("template execution error: %v", e.Err)
}

func (e TemplateExecError) Unwrap() error {
	return e.Err
}

func (e TemplateExecError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeExec,
			Text: "template execution error: {{.Err}}",
			Hint: "check that all referenced variables exist in data",
			Help: "template execution failed, usually due to missing or mistyped variable names",
			Data: e,
			Span: &e.Span,
		},
	}
}

type DestDirMissingError struct {
	Path          string
	Span          spec.Span
	Err           error
	DirSteps      []string
	DirStepExists bool
}

func (e DestDirMissingError) Error() string {
	return fmt.Sprintf("destination directory %q does not exist", e.Path)
}

func (e DestDirMissingError) WithDirSteps(dirSteps []string) error {
	e.DirSteps, e.DirStepExists = sharedop.FilterDirStepHints(e.Path, dirSteps)
	return e
}

func (e DestDirMissingError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeDestDirMissing,
			Text: `destination directory "{{.Path}}" does not exist`,
			Hint: sharedop.DestDirMissingHint,
			Help: "the template step does not create directories automatically",
			Data: e,
			Span: &e.Span,
		},
	}
}

func (e DestDirMissingError) DeferredResource() spec.Resource {
	return spec.PathResource(e.Path)
}
