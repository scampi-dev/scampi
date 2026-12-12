// SPDX-License-Identifier: GPL-3.0-only

package linker

import (
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
)

// UnresolvedError is returned when a stub declaration has no matching
// entry in the engine registry.
type UnresolvedError struct {
	Kind string // "step", "target", "type"
	Name string
}

func (e *UnresolvedError) Error() string      { return "unresolved " + e.Kind + ": " + e.Name }
func (e *UnresolvedError) GetCode() errs.Code { return CodeUnresolved }

// ConfigReadError is returned when the config file itself cannot be read,
// before the lang pipeline even starts.
type ConfigReadError struct {
	Path  string
	Cause error
}

type configReadData struct {
	Path   string
	Reason string
}

func (e *ConfigReadError) Error() string {
	return "cannot read config file " + e.Path + ": " + e.Cause.Error()
}

func (e *ConfigReadError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeConfigRead,
			Text: `cannot read config file "{{.Path}}": {{.Reason}}`,
			Hint: "check that the file exists and is readable; " +
				"a relative path resolves from the current working directory",
			Data: configReadData{
				Path:   e.Path,
				Reason: e.Cause.Error(),
			},
			Span: &spec.Span{Filename: e.Path},
		},
	}
}

// DuplicateTargetError reports two target declarations sharing a name.
//
// Targets are keyed by name, so this is not a cosmetic clash: the second
// declaration wins the map while the deploy's target list keeps both
// references. The first host is then never touched and the second has the
// whole step list applied to it twice, concurrently.
type DuplicateTargetError struct {
	Name      string
	Kind      string
	FirstKind string
	FirstAt   string
	Span      spec.Span
}

func (e *DuplicateTargetError) Error() string {
	return "duplicate target name: " + e.Name
}

func (e *DuplicateTargetError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeDuplicateTarget,
			Text: `two targets are both named "{{.Name}}"`,
			Hint: `rename one of them, for example "{{.Name}}-2"`,
			Help: "first declared as {{.FirstKind}} at {{.FirstAt}}, " +
				"redeclared here as {{.Kind}}.\n" +
				"Targets are keyed by name, so only the second survives: " +
				"the first host would never be configured, and the second " +
				"would have every step applied to it twice at once.",
			Data: e,
			Span: &e.Span,
		},
	}
}
