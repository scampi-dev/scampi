// SPDX-License-Identifier: GPL-3.0-only

package copy

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/render/template"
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

func checkCopy(t *testing.T, tgt target.Target, src []byte) (spec.CheckResult, []spec.DriftDetail) {
	t.Helper()
	return checkCopyRef(t, tgt, src, spec.SourceRef{Kind: spec.SourceFile, Path: "/src.bin"})
}

// checkCopyRef drives Check with a specific source reference, which is what
// separates "reads the source" from "trusts the declared checksum".
func checkCopyRef(
	t *testing.T,
	tgt target.Target,
	src []byte,
	ref spec.SourceRef,
) (spec.CheckResult, []spec.DriftDetail) {
	t.Helper()

	ctl := controller.NewMem()
	if src != nil {
		ctl.Files["/src.bin"] = src
	}

	op := &copyFileOp{
		src:    "/src.bin",
		srcRef: ref,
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

	result, _ := checkCopy(t, tgt, content)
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

	result, drift := checkCopy(t, tgt, []byte("fresh content"))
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

	result, drift := checkCopy(t, tgt, []byte("new file"))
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

	result, _ := checkCopy(t, tgt, content)
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied", result)
	}
	if n := inner.reads["/opt/artifact.bin"]; n == 0 {
		t.Error("fallback did not read the destination, so it cannot have compared content")
	}
}

// Declared-checksum sources (#583)
// -----------------------------------------------------------------------------

// urlRef is a source whose content the config already names. sha256("hello").
func urlRef() spec.SourceRef {
	return spec.SourceRef{
		Kind: spec.SourceURL,
		Path: "/src.bin",
		URL:  "https://example.com/artifact.bin",
		Checksum: spec.Checksum{
			Algo: spec.AlgoSHA256,
			Hex:  "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		},
	}
}

func Test_CopyFileOp_HonorsDeclaredChecksum(t *testing.T) {
	// The source is absent on purpose: a converged destination that already
	// matches the declared digest must not need it downloaded at all.
	tgt := newCountingTarget()
	seed(tgt, []byte("hello"))

	result, _ := checkCopyRef(t, tgt, nil, urlRef())
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied", result)
	}
	if n := tgt.reads["/opt/artifact.bin"]; n != 0 {
		t.Errorf("destination was read %d times; a digest comparison reads it zero", n)
	}
}

func Test_CopyFileOp_ReportsDriftAgainstDeclaredChecksum(t *testing.T) {
	tgt := newCountingTarget()
	seed(tgt, []byte("stale"))

	result, drift := checkCopyRef(t, tgt, nil, urlRef())
	if result != spec.CheckUnsatisfied {
		t.Fatalf("result: got %v, want unsatisfied", result)
	}
	if len(drift) != 1 || drift[0].Field != "content" {
		t.Fatalf("drift: got %+v, want one content entry", drift)
	}
	// The source was never read, so the desired side can only name the
	// digest, not a byte count.
	if drift[0].Desired != "sha256:2cf24dba5fb0" {
		t.Errorf("drift desired: got %q, want the short declared digest", drift[0].Desired)
	}
}

// countingCtl records controller-side reads. The source read is the cost
// #583 is about, and only a counter can assert it is gone: hashing from page
// cache is fast enough that a timing assertion would pass either way.
type countingCtl struct {
	*controller.Mem
	reads map[string]int
}

func newCountingCtl() *countingCtl {
	return &countingCtl{Mem: controller.NewMem(), reads: map[string]int{}}
}

func (c *countingCtl) ReadFile(ctx context.Context, path string) ([]byte, error) {
	c.reads[path]++
	return c.Mem.ReadFile(ctx, path)
}

func Test_CopyFileOp_LeavesSourceUnreadOnCheck(t *testing.T) {
	content := []byte("the same bytes on both sides")

	ctl := newCountingCtl()
	ctl.Files["/src.bin"] = content

	tgt := newCountingTarget()
	seed(tgt, content)

	op := &copyFileOp{
		src:    "/src.bin",
		srcRef: spec.SourceRef{Kind: spec.SourceFile, Path: "/src.bin"},
		dest:   "/opt/artifact.bin",
	}

	result, _, err := op.Check(t.Context(), ctl, tgt)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied", result)
	}
	if n := ctl.reads["/src.bin"]; n != 0 {
		t.Errorf("source was read %d times; both sides hash where they lie", n)
	}
	if n := tgt.reads["/opt/artifact.bin"]; n != 0 {
		t.Errorf("destination was read %d times; both sides hash where they lie", n)
	}
}

func Test_CopyFileOp_IgnoresNonSHA256Checksum(t *testing.T) {
	// FileDigest speaks SHA-256 only, and converting needs the bytes, which
	// is the cost being avoided - so another algorithm must read the source.
	content := []byte("hello")
	ref := urlRef()
	ref.Checksum.Algo = spec.AlgoSHA512

	tgt := newCountingTarget()
	seed(tgt, content)

	result, _ := checkCopyRef(t, tgt, content, ref)
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied via the normal path", result)
	}
}

func renderedHint(t *testing.T, err CopyDestDirMissingError) string {
	t.Helper()
	tmpl := event.TemplateOf(err.Diagnostic())
	hint, ok := template.Render(tmpl.HintField())
	if !ok {
		t.Fatal("hint rendered empty")
	}
	return hint
}

func Test_CopyDestDirMissing_ReportsDirSteps(t *testing.T) {
	err := CopyDestDirMissingError{
		Path:     "/tmp/scampi-test/mydir",
		DirSteps: []string{"/tmp/scampi-test/mydir2", "/opt/app"},
	}

	want := "no dir step creates \"/tmp/scampi-test/mydir\"\n" +
		"dir steps in this deploy:\n" +
		"  - dir(path=\"/tmp/scampi-test/mydir2\")\n" +
		"  - dir(path=\"/opt/app\")"
	if got := renderedHint(t, err); got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

func Test_CopyDestDirMissing_ReportsGenericHint(t *testing.T) {
	err := CopyDestDirMissingError{Path: "/tmp/scampi-test/mydir"}

	want := "create the destination directory before running this step"
	if got := renderedHint(t, err); got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

func Test_CopyDestDirMissing_ReportsOrderingWhenDirStepExists(t *testing.T) {
	err := (CopyDestDirMissingError{Path: "/srv/web"}).WithDirSteps([]string{"/srv/web", "/etc/app"})
	typed, ok := err.(CopyDestDirMissingError)
	if !ok {
		t.Fatalf("expected CopyDestDirMissingError, got %T", err)
	}
	if !typed.DirStepExists {
		t.Fatal("expected DirStepExists=true when missing path matches a dir step")
	}
	for _, d := range typed.DirSteps {
		if d == "/srv/web" {
			t.Fatalf("missing path should be omitted from DirSteps, got %v", typed.DirSteps)
		}
	}
	hint := renderedHint(t, typed)
	if strings.Contains(hint, "no dir step creates") {
		t.Fatalf("exact-match hint must not claim no dir step creates the path: %q", hint)
	}
	if !strings.Contains(hint, "requires") {
		t.Fatalf("exact-match hint should suggest requires/ordering: %q", hint)
	}
}
