// SPDX-License-Identifier: GPL-3.0-only

package copy

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/step/sharedop"
	"scampi.dev/scampi/internal/step/sharedop/fileop"
	"scampi.dev/scampi/internal/target"
)

const copyFileID = "copy_file"

type copyFileOp struct {
	sharedop.BaseOp
	src    string
	srcRef spec.SourceRef
	dest   string
	verify string
	backup bool
}

func (op *copyFileOp) getContent(ctx context.Context, ctl controller.Controller, tgt target.Target) ([]byte, error) {
	var (
		data []byte
		err  error
	)
	if op.srcRef.Kind == spec.SourceTargetFile {
		// Read from the target itself (#286). Composes with everything
		// that already takes posix.Source - same drift / perm /
		// ownership management, just a different read side.
		fsTgt := target.Must[target.Filesystem](copyFileID, tgt)
		data, err = fsTgt.ReadFile(ctx, op.src)
	} else {
		data, err = ctl.ReadFile(ctx, op.src)
	}
	if err != nil {
		return nil, CopySourceMissingError{
			Path: op.src,
			Err:  err,
			Span: op.SrcSpan,
		}
	}
	return data, nil
}

func (op *copyFileOp) Check(
	ctx context.Context,
	ctl controller.Controller,
	tgt target.Target,
) (spec.CheckResult, []spec.DriftDetail, error) {
	fsTgt := target.Must[target.Filesystem](copyFileID, tgt)

	// A declared checksum names the content, so a converged destination can
	// be confirmed without reading the source, and for a URL source without
	// downloading it at all (#583).
	if same, destSize, handled, derr := sharedop.DestMatchesDeclared(
		ctx,
		fsTgt,
		tgt,
		op.dest,
		op.srcRef,
	); handled && derr == nil {
		if same {
			return spec.CheckSatisfied, nil, nil
		}
		return spec.CheckUnsatisfied,
			op.contentDrift(destSize, sharedop.ShortDigest(op.srcRef.Checksum)),
			nil
	}

	// Both sides hashed where they lie, so a converged check never pulls the
	// artifact into memory to answer "did it change" (#583).
	if same, destSize, handled, derr := sharedop.DestMatchesSource(
		ctx,
		ctl,
		fsTgt,
		tgt,
		op.dest,
		op.srcRef,
	); handled && derr == nil {
		if same {
			return spec.CheckSatisfied, nil, nil
		}
		// A stat, not a read: the drift line still names the size the
		// destination should end up at.
		desired := "different content"
		if meta, serr := ctl.Stat(ctx, op.srcRef.Path); serr == nil && meta.Exists {
			desired = fmt.Sprintf("%d bytes", meta.Size)
		}
		return spec.CheckUnsatisfied, op.contentDrift(destSize, desired), nil
	}

	srcData, err := op.getContent(ctx, ctl, tgt)
	if err != nil {
		if result, drift, ok := sharedop.CheckSourcePending(op.srcRef, "content"); ok {
			return result, drift, nil
		}
		return spec.CheckUnsatisfied, nil, err
	}

	if _, err := fsTgt.Stat(ctx, filepath.Dir(op.dest)); err != nil {
		return spec.CheckUnsatisfied, nil, CopyDestDirMissingError{
			Path: filepath.Dir(op.dest),
			Err:  err,
			Span: op.DestSpan,
		}
	}

	same, destSize, err := sharedop.DestMatches(ctx, fsTgt, tgt, op.dest, srcData)
	if err != nil {
		return spec.CheckUnsatisfied, []spec.DriftDetail{{
			Field:   "content",
			Desired: fmt.Sprintf("%d bytes", len(srcData)),
		}}, nil
	}

	if !same {
		return spec.CheckUnsatisfied,
			op.contentDrift(destSize, fmt.Sprintf("%d bytes", len(srcData))),
			nil
	}

	return spec.CheckSatisfied, nil, nil
}

// contentDrift builds the drift report for a destination whose content is
// wrong. desired is whatever the caller can say about the wanted content:
// a byte count when it has the bytes, the declared digest when it does not.
func (op *copyFileOp) contentDrift(destSize int64, desired string) []spec.DriftDetail {
	current := ""
	if destSize != sharedop.DestAbsent {
		current = fmt.Sprintf("%d bytes", destSize)
	}
	drift := []spec.DriftDetail{{
		Field:   "content",
		Current: current,
		Desired: desired,
	}}
	if op.backup {
		drift = append(drift, spec.DriftDetail{
			Field:   "backup",
			Desired: op.dest + ".*.bak",
		})
	}
	return drift
}

func (op *copyFileOp) Execute(ctx context.Context, ctl controller.Controller, tgt target.Target) (spec.Result, error) {
	fsTgt := target.Must[target.Filesystem](copyFileID, tgt)

	srcData, err := op.getContent(ctx, ctl, tgt)
	if err != nil {
		return spec.Result{}, err
	}

	if _, err := fsTgt.Stat(ctx, filepath.Dir(op.dest)); err != nil {
		return spec.Result{}, CopyDestDirMissingError{
			Path: filepath.Dir(op.dest),
			Err:  err,
			Span: op.DestSpan,
		}
	}

	destData, err := fsTgt.ReadFile(ctx, op.dest)
	if err == nil && bytes.Equal(srcData, destData) {
		return spec.Result{Changed: false}, nil
	}

	if op.backup {
		if err := fileop.Backup(ctx, fsTgt, op.dest); err != nil {
			return spec.Result{}, sharedop.DiagnoseTargetError(err)
		}
	}

	if op.verify != "" {
		if err := fileop.VerifiedWrite(ctx, tgt, op.dest, srcData, op.verify); err != nil {
			return spec.Result{}, sharedop.DiagnoseTargetError(err)
		}
		return spec.Result{Changed: true}, nil
	}

	if err := fsTgt.WriteFile(ctx, op.dest, srcData); err != nil {
		return spec.Result{}, sharedop.DiagnoseTargetError(err)
	}

	return spec.Result{Changed: true}, nil
}

func (op *copyFileOp) RequiredCapabilities() capability.Capability {
	if op.verify != "" {
		return capability.Filesystem | capability.Command
	}
	return capability.Filesystem
}

func (op *copyFileOp) DesiredContent(
	ctx context.Context,
	ctl controller.Controller,
	tgt target.Target,
) ([]byte, error) {
	return op.getContent(ctx, ctl, tgt)
}

func (op *copyFileOp) CurrentContent(ctx context.Context, _ controller.Controller, tgt target.Target) ([]byte, error) {
	fsTgt := target.Must[target.Filesystem](copyFileID, tgt)
	return fsTgt.ReadFile(ctx, op.dest)
}

func (op *copyFileOp) DestPath() string {
	return op.dest
}

func (op *copyFileOp) Describe() spec.PlanLine {
	return spec.PlanLine{
		ID:   copyFileID,
		Text: `copy "{{.Src}}" -> "{{.Dest}}"`,
		Data: struct {
			Src  string
			Dest string
		}{
			Src:  op.srcRef.DisplayPath(),
			Dest: op.dest,
		},
	}
}

func (op *copyFileOp) Inspect() []spec.InspectField {
	fields := []spec.InspectField{
		{Label: "src", Value: op.srcRef.DisplayPath()},
		{Label: "dest", Value: op.dest},
	}
	if op.verify != "" {
		fields = append(fields, spec.InspectField{Label: "verify", Value: op.verify})
	}
	return fields
}

// Errors
// -----------------------------------------------------------------------------

type CopySourceMissingError struct {
	Path string
	Span spec.Span
	Err  error
}

func (e CopySourceMissingError) Error() string {
	return fmt.Sprintf("source file %q does not exist", e.Path)
}

func (e CopySourceMissingError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeSourceMissing,
			Text: `source file "{{.Path}}" does not exist`,
			Hint: "ensure the source file exists and is readable",
			Help: "the copy step cannot proceed without a readable source file",
			Data: e,
			Span: &e.Span,
		},
	}
}

type CopyDestDirMissingError struct {
	Path          string
	Span          spec.Span
	Err           error
	DirSteps      []string
	DirStepExists bool
}

func (e CopyDestDirMissingError) Error() string {
	return fmt.Sprintf("destination directory %q does not exist", e.Path)
}

func (e CopyDestDirMissingError) WithDirSteps(dirSteps []string) error {
	e.DirSteps, e.DirStepExists = sharedop.FilterDirStepHints(e.Path, dirSteps)
	return e
}

func (e CopyDestDirMissingError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeDestDirMissing,
			Text: `destination directory "{{.Path}}" does not exist`,
			Hint: sharedop.DestDirMissingHint,
			Help: "the copy step does not create directories automatically",
			Data: e,
			Span: &e.Span,
		},
	}
}

func (e CopyDestDirMissingError) DeferredResource() spec.Resource {
	return spec.PathResource(e.Path)
}
