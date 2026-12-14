// SPDX-License-Identifier: GPL-3.0-only

package copy

import (
	"context"
	"io/fs"
	"testing"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

// countingTarget records destination reads. The point of #557 is that a
// converged check must not read the destination at all, and only a counter
// can assert that: timing it would pass on a fast local bridge, where
// hashing 50MB costs about what transferring it costs.
type countingTarget struct {
	*target.MemTarget
	reads map[string]int
}

func newCountingTarget() *countingTarget {
	return &countingTarget{MemTarget: target.NewMemTarget(), reads: map[string]int{}}
}

func (c *countingTarget) ReadFile(ctx context.Context, path string) ([]byte, error) {
	c.reads[path]++
	return c.MemTarget.ReadFile(ctx, path)
}

// digestlessTarget stands in for a host with no sha256sum, shasum or
// openssl. The Filesystem methods are forwarded by hand rather than embedded,
// because embedding would promote FileDigest and the type assertion under
// test would succeed.
type digestlessTarget struct{ inner *countingTarget }

func (d *digestlessTarget) Capabilities() capability.Capability { return d.inner.Capabilities() }

func (d *digestlessTarget) Stat(ctx context.Context, p string) (fs.FileInfo, error) {
	return d.inner.Stat(ctx, p)
}

func (d *digestlessTarget) ReadDir(ctx context.Context, p string) ([]fs.DirEntry, error) {
	return d.inner.ReadDir(ctx, p)
}

func (d *digestlessTarget) ReadFile(ctx context.Context, p string) ([]byte, error) {
	return d.inner.ReadFile(ctx, p)
}

func (d *digestlessTarget) WriteFile(ctx context.Context, p string, b []byte) error {
	return d.inner.WriteFile(ctx, p, b)
}

func (d *digestlessTarget) Remove(ctx context.Context, p string) error {
	return d.inner.Remove(ctx, p)
}

func (d *digestlessTarget) Mkdir(ctx context.Context, p string, m fs.FileMode) error {
	return d.inner.Mkdir(ctx, p, m)
}

func checkCopy(t *testing.T, tgt target.Target, src, dest []byte) (spec.CheckResult, []spec.DriftDetail) {
	t.Helper()

	ctl := controller.NewMem()
	ctl.Files["/src.bin"] = src

	op := &copyFileOp{
		src:    "/src.bin",
		srcRef: spec.SourceRef{Kind: spec.SourceLocal, Path: "/src.bin"},
		dest:   "/opt/artifact.bin",
	}

	result, drift, err := op.Check(t.Context(), ctl, tgt)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return result, drift
}

func seed(tgt *countingTarget, dest []byte) {
	tgt.Dirs["/opt"] = fs.FileMode(0o755)
	if dest != nil {
		tgt.Files["/opt/artifact.bin"] = dest
	}
}

// Test_CopyFileOp_DetectsDriftByDigest pins #557: a converged check compares
// digests and never pulls the destination across the wire.
func Test_CopyFileOp_DetectsDriftByDigest(t *testing.T) {
	content := []byte("the same bytes on both sides")

	tgt := newCountingTarget()
	seed(tgt, content)

	result, _ := checkCopy(t, tgt, content, content)
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied", result)
	}
	if n := tgt.reads["/opt/artifact.bin"]; n != 0 {
		t.Errorf("destination was read %d times; a digest comparison reads it zero", n)
	}
}

// Test_CopyFileOp_ReportsDriftByDigest covers the other branch: differing
// content must still be drift, with the sizes the report shows.
func Test_CopyFileOp_ReportsDriftByDigest(t *testing.T) {
	tgt := newCountingTarget()
	seed(tgt, []byte("stale"))

	result, drift := checkCopy(t, tgt, []byte("fresh content"), nil)
	if result != spec.CheckUnsatisfied {
		t.Fatalf("result: got %v, want unsatisfied", result)
	}
	if len(drift) != 1 || drift[0].Field != "content" {
		t.Fatalf("drift: got %+v, want one content entry", drift)
	}
	if drift[0].Current != "5 bytes" {
		t.Errorf("drift current: got %q, want %q", drift[0].Current, "5 bytes")
	}
	if drift[0].Desired != "13 bytes" {
		t.Errorf("drift desired: got %q, want %q", drift[0].Desired, "13 bytes")
	}
}

// Test_CopyFileOp_ReportsMissingDestination keeps the absent-file path
// working: FileDigest reports ErrNotExist rather than an empty digest, and
// that must read as drift, not as an error.
func Test_CopyFileOp_ReportsMissingDestination(t *testing.T) {
	tgt := newCountingTarget()
	seed(tgt, nil)

	result, drift := checkCopy(t, tgt, []byte("new file"), nil)
	if result != spec.CheckUnsatisfied {
		t.Fatalf("result: got %v, want unsatisfied", result)
	}
	if len(drift) != 1 || drift[0].Desired != "8 bytes" {
		t.Fatalf("drift: got %+v, want one entry desiring 8 bytes", drift)
	}
}

// Test_CopyFileOp_FallsBackWithoutDigestSupport covers the slow path, which
// has to stay correct: a target with no digest tool still detects both
// convergence and drift, by reading the destination.
func Test_CopyFileOp_FallsBackWithoutDigestSupport(t *testing.T) {
	content := []byte("the same bytes on both sides")

	inner := newCountingTarget()
	seed(inner, content)
	tgt := &digestlessTarget{inner: inner}

	if _, ok := target.Target(tgt).(target.FileDigest); ok {
		t.Fatal("digestlessTarget must not satisfy FileDigest, or this tests nothing")
	}

	result, _ := checkCopy(t, tgt, content, content)
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied", result)
	}
	if n := inner.reads["/opt/artifact.bin"]; n == 0 {
		t.Error("fallback did not read the destination, so it cannot have compared content")
	}
}
