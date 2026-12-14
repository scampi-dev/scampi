// SPDX-License-Identifier: GPL-3.0-only

package copy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
	if op.srcRef.Kind == spec.SourceTarget {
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

	same, destSize, err := op.destMatches(ctx, fsTgt, tgt, srcData)
	if err != nil {
		return spec.CheckUnsatisfied, []spec.DriftDetail{{
			Field:   "content",
			Desired: fmt.Sprintf("%d bytes", len(srcData)),
		}}, nil
	}

	if !same {
		drift := []spec.DriftDetail{{
			Field:   "content",
			Current: fmt.Sprintf("%d bytes", destSize),
			Desired: fmt.Sprintf("%d bytes", len(srcData)),
		}}
		if op.backup {
			drift = append(drift, spec.DriftDetail{
				Field:   "backup",
				Desired: op.dest + ".*.bak",
			})
		}
		return spec.CheckUnsatisfied, drift, nil
	}

	return spec.CheckSatisfied, nil, nil
}

// destMatches reports whether the destination already holds srcData, and the
// destination's size for the drift report.
//
// Prefers a digest from the target: comparing a 70MB artifact then costs one
// round trip and 64 bytes rather than 70MB on the wire, per host, per run
// (#557). Falls back to reading the file whole when the target cannot hash
// in place, which is correct but is the cost this exists to avoid.
func (op *copyFileOp) destMatches(
	ctx context.Context,
	fsTgt target.Filesystem,
	tgt target.Target,
	srcData []byte,
) (same bool, destSize int64, err error) {
	if dig, ok := tgt.(target.FileDigest); ok {
		destDigest, derr := dig.FileDigest(ctx, op.dest)
		if derr == nil {
			srcSum := sha256.Sum256(srcData)
			if hex.EncodeToString(srcSum[:]) == destDigest {
				return true, int64(len(srcData)), nil
			}
			// Size is only for the drift line, so a Stat failure here must
			// not turn a real difference into an error.
			if info, serr := fsTgt.Stat(ctx, op.dest); serr == nil {
				return false, info.Size(), nil
			}
			return false, 0, nil
		}
		if !errors.Is(derr, target.ErrCommandNotFound) {
			return false, 0, derr
		}
	}

	destData, err := fsTgt.ReadFile(ctx, op.dest)
	if err != nil {
		return false, 0, err
	}
	return bytes.Equal(srcData, destData), int64(len(destData)), nil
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
	Path string
	Span spec.Span
	Err  error
}

func (e CopyDestDirMissingError) Error() string {
	return fmt.Sprintf("destination directory %q does not exist", e.Path)
}

func (e CopyDestDirMissingError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeDestDirMissing,
			Text: `destination directory "{{.Path}}" does not exist`,
			Hint: "create the destination directory before running this step",
			Help: "the copy step does not create directories automatically",
			Data: e,
			Span: &e.Span,
		},
	}
}

func (e CopyDestDirMissingError) DeferredResource() spec.Resource {
	return spec.PathResource(e.Path)
}
