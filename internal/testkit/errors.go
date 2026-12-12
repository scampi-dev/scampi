// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
)

// TestPass is emitted when an assertion (or `expect` matcher) passes.
type TestPass struct {
	Description string
}

func (e TestPass) Error() string { return e.Description }

func (e TestPass) Diagnostic() event.Event {
	return event.Info{
		Template: event.Template{
			ID:   CodeTestPass,
			Text: "{{.Description}}",
			Data: e,
		},
	}
}

// TestFail is emitted when an assertion (or `expect` matcher) fails.
type TestFail struct {
	Description string
	Expected    string
	Actual      string
	Span        spec.Span
}

func (e TestFail) Error() string { return e.Description }

func (e TestFail) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeTestFail,
			Text: "{{.Description}}",
			Hint: "expected: {{.Expected}}\nactual:   {{.Actual}}",
			Data: e,
			Span: &e.Span,
		},
	}
}

// DuplicateMockError reports two distinct test.target_in_memory
// declarations sharing one name.
type DuplicateMockError struct {
	Name string
}

func (e *DuplicateMockError) Error() string {
	return "testkit: duplicate mock target name " + e.Name
}

func (e *DuplicateMockError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeDuplicateMock,
			Text: `two test.target_in_memory declarations are both named "{{.Name}}"`,
			Hint: "give each mock its own name",
			Help: "Mocks are keyed by name, so same-named declarations share " +
				"one mock and only one set of `expect` and `initial` values " +
				"survives. The test would still report as passing.",
			Data: e,
		},
	}
}

// UnusedMockError reports a mock that declares expectations but is
// listed in no deploy's targets, so nothing ever verified it.
type UnusedMockError struct {
	Name string
}

func (e *UnusedMockError) Error() string {
	return "testkit: mock " + e.Name + " declares expect but is used by no deploy"
}

func (e *UnusedMockError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeUnusedMock,
			Text: `mock "{{.Name}}" declares expect but no deploy targets it`,
			Hint: `add "{{.Name}}" to a deploy's targets list, or drop its expect block`,
			Help: "Expectations are only verified for mocks the engine actually " +
				"ran against. A typo in a targets list disables a test's " +
				"assertions while it still reports as passing.",
			Data: e,
		},
	}
}

// TestSummary is emitted at the end of a test file run with the
// total pass/fail counts.
type TestSummary struct {
	File   string
	Passed int
	Failed int
}

func (e TestSummary) Error() string { return e.File }

func (e TestSummary) Diagnostic() event.Event {
	return event.Info{
		Template: event.Template{
			ID:   CodeTestSummary,
			Text: "{{.File}}: {{.Passed}} passed, {{.Failed}} failed",
			Data: e,
		},
	}
}

// TestError is emitted when a test cannot be evaluated at all
// (infrastructure failure: file not found, broken setup, ...).
type TestError struct {
	Detail string
	Hint   string
}

func (e TestError) Error() string { return e.Detail }

func (e TestError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeTestError,
			Text: "{{.Detail}}",
			Hint: "{{.Hint}}",
			Data: e,
		},
	}
}
