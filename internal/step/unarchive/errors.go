// SPDX-License-Identifier: GPL-3.0-only

package unarchive

import (
	"fmt"
	"strings"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
)

// UnsupportedArchiveError is raised at plan time for unknown archive extensions.
type UnsupportedArchiveError struct {
	Path string
	Span spec.Span
}

func (e UnsupportedArchiveError) Error() string {
	return fmt.Sprintf("unsupported archive format: %q", e.Path)
}

func (e UnsupportedArchiveError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeUnsupportedArchive,
			Text: `unsupported archive format: "{{.Path}}"`,
			Hint: "supported: .tar.gz, .tgz, .tar.bz2, .tbz2, .tar.xz, .txz, .tar.zst, .tzst, .tar, .zip",
			Data: e,
			Span: &e.Span,
		},
	}
}

// ArchiveNotFoundError is raised when the source archive does not exist.
type ArchiveNotFoundError struct {
	Path string
	Span spec.Span
	Err  error
}

func (e ArchiveNotFoundError) Error() string {
	return fmt.Sprintf("source archive %q does not exist", e.Path)
}

func (e ArchiveNotFoundError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeArchiveNotFound,
			Text: `source archive "{{.Path}}" does not exist`,
			Hint: "ensure the archive file exists and is readable",
			Data: e,
			Span: &e.Span,
		},
	}
}

// ExtractionError is raised when the extract command fails.
type ExtractionError struct {
	Cmd    string
	Stderr string
	Advice string
	Span   spec.Span
}

func (e ExtractionError) Error() string {
	return fmt.Sprintf("extraction failed: %s: %s", e.Cmd, e.Stderr)
}

func (e ExtractionError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeExtractionFailed,
			Text: `extraction failed: {{.Cmd}}`,
			Hint: "{{.Advice}}",
			Help: "{{.Stderr}}",
			Data: e,
			Span: &e.Span,
		},
	}
}

// ArchiveReadError is raised when reading archive contents fails during extraction.
type ArchiveReadError struct {
	Format string
	Entry  string
	Err    error
}

func (e ArchiveReadError) Error() string {
	if e.Entry != "" {
		return fmt.Sprintf("reading %s entry %q: %v", e.Format, e.Entry, e.Err)
	}
	return fmt.Sprintf("reading %s: %v", e.Format, e.Err)
}

func (e ArchiveReadError) Unwrap() error { return e.Err }

func (e ArchiveReadError) Diagnostic() event.Event {
	if e.Entry != "" {
		return event.Error{
			Impact: event.ImpactAbort,
			Template: event.Template{
				ID:   CodeArchiveReadEntry,
				Text: `reading {{.Format}} entry "{{.Entry}}" failed`,
				Hint: "the archive may be corrupt or truncated",
				Data: e,
			},
		}
	}
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeArchiveRead,
			Text: "reading {{.Format}} failed",
			Hint: "the archive may be corrupt or truncated",
			Data: e,
		},
	}
}

// EntryEscapesDestError is raised when an archive entry resolves to a path
// outside the destination directory.
type EntryEscapesDestError struct {
	Entry string
	Dest  string
}

func (e EntryEscapesDestError) Error() string {
	return fmt.Sprintf("archive entry %q escapes destination %q", e.Entry, e.Dest)
}

func (e EntryEscapesDestError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeEntryEscapesDest,
			Text: `archive entry "{{.Entry}}" would be written outside "{{.Dest}}"`,
			Hint: "the archive is malformed or hostile; extract it by hand " +
				"and inspect it before trusting it",
			Help: "Entry names are relative to the destination. One " +
				"resolving outside it would let the archive write anywhere " +
				"the target can reach, so extraction stops here rather " +
				"than planting part of it.",
			Data: e,
		},
	}
}

func extractionAdvice(stderr string) string {
	lower := strings.ToLower(stderr)
	if strings.Contains(lower, "cannot open") ||
		strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "operation not permitted") {
		return "target contains files not writable by the connecting user - check ownership with ls -la"
	}
	return "check that the archive is not corrupt and required tools are installed"
}

// PartialOwnershipError is raised at plan time when owner is set without group
// or vice versa.
type PartialOwnershipError struct {
	Set     string
	Missing string
	Span    spec.Span
}

func (e PartialOwnershipError) Error() string {
	return fmt.Sprintf("%s is set but %s is empty - set both or neither", e.Set, e.Missing)
}

func (e PartialOwnershipError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodePartialOwnership,
			Text: `{{.Set}} is set but {{.Missing}} is empty`,
			Hint: `add {{.Missing}}="<value>" or remove {{.Set}}`,
			Data: e,
			Span: &e.Span,
		},
	}
}
