// SPDX-License-Identifier: GPL-3.0-only

package fileop

import (
	"context"
	"fmt"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

// RejectDirDest returns DestIsDirError when dest is an existing directory.
func RejectDirDest(ctx context.Context, tgt target.Filesystem, dest string, span spec.Span) error {
	if info, err := tgt.Stat(ctx, dest); err == nil && info.IsDir() {
		return DestIsDirError{Path: dest, Span: span}
	}
	return nil
}

// DestIsDirError is returned when a file step's destination is a directory.
type DestIsDirError struct {
	Path string
	Span spec.Span
}

func (e DestIsDirError) Error() string {
	return fmt.Sprintf("destination %q is a directory", e.Path)
}

func (e DestIsDirError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeDestIsDir,
			Text: `destination "{{.Path}}" is a directory`,
			Hint: `set dest to a file path, such as "{{.Path}}/<filename>", or remove the directory`,
			Data: e,
			Span: &e.Span,
		},
	}
}
