// SPDX-License-Identifier: GPL-3.0-only

package unarchive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"scampi.dev/scampi/internal/target"
)

// tarWith builds an in-memory tar carrying one regular file per name.
func tarWith(t *testing.T, names ...string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, name := range names {
		body := []byte("payload")
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatalf("tar header %q: %v", name, err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatalf("tar body %q: %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

// zipWith builds an in-memory zip carrying one file per name.
func zipWith(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write([]byte("payload")); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Destination escape
// -----------------------------------------------------------------------------

// escapes lists entry names that must never be written. The sibling-prefix
// case is the one the old HasPrefix guard let through: dest "/opt/app" plus
// "../app-backup/x" cleans to "/opt/app-backup/x", which has "/opt/app" as a
// string prefix.
var escapes = []struct {
	name  string
	entry string
}{
	{"sibling prefix", "../app-backup/pwned"},
	{"parent", "../pwned"},
	{"deep parent", "../../../etc/pwned"},
	{"nested traversal", "sub/../../pwned"},
}

func Test_ExtractTar_RejectsEscapingEntries(t *testing.T) {
	for _, tc := range escapes {
		t.Run(tc.name, func(t *testing.T) {
			tgt := target.NewMemTarget()
			err := extractTar(t.Context(), tgt, tarWith(t, tc.entry), "/opt/app")

			var escape EntryEscapesDestError
			if !errors.As(err, &escape) {
				t.Fatalf("expected EntryEscapesDestError, got %T: %v", err, err)
			}
			assertNothingOutsideDest(t, tgt, "/opt/app")
		})
	}
}

func Test_ExtractZip_RejectsEscapingEntries(t *testing.T) {
	for _, tc := range escapes {
		t.Run(tc.name, func(t *testing.T) {
			tgt := target.NewMemTarget()
			err := extractZip(t.Context(), tgt, zipWith(t, tc.entry), "/opt/app")

			var escape EntryEscapesDestError
			if !errors.As(err, &escape) {
				t.Fatalf("expected EntryEscapesDestError, got %T: %v", err, err)
			}
			assertNothingOutsideDest(t, tgt, "/opt/app")
		})
	}
}

// A hostile entry must stop the whole extraction, not just be skipped: the
// old code continued, so an archive planted everything it could and the step
// still reported success.
func Test_ExtractTar_StopsBeforeWritingLaterEntries(t *testing.T) {
	tgt := target.NewMemTarget()
	archive := tarWith(t, "../app-backup/pwned", "legit.txt")
	err := extractTar(t.Context(), tgt, archive, "/opt/app")

	if err == nil {
		t.Fatal("expected the extraction to abort")
	}
	if _, ok := tgt.Files["/opt/app/legit.txt"]; ok {
		t.Error("extraction continued past a hostile entry")
	}
}

// An absolute entry name is relocated under dest rather than rejected,
// matching what GNU tar does when it strips a leading slash. It cannot
// escape, because filepath.Join discards the root, so this is a safe
// behavior worth pinning rather than a hole.
func Test_ExtractTar_KeepsAbsoluteEntriesInsideDest(t *testing.T) {
	tgt := target.NewMemTarget()
	if err := extractTar(t.Context(), tgt, tarWith(t, "/etc/pwned"), "/opt/app"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, escaped := tgt.Files["/etc/pwned"]; escaped {
		t.Fatal("absolute entry written outside the destination")
	}
	if _, ok := tgt.Files["/opt/app/etc/pwned"]; !ok {
		t.Errorf("expected the entry under dest, files are %v", keys(tgt.Files))
	}
}

func Test_ExtractTar_AcceptsOrdinaryEntries(t *testing.T) {
	tgt := target.NewMemTarget()
	archive := tarWith(t, "bin/tool", "conf/app.yml")
	err := extractTar(t.Context(), tgt, archive, "/opt/app")
	if err != nil {
		t.Fatalf("legitimate archive rejected: %v", err)
	}
	for _, want := range []string{"/opt/app/bin/tool", "/opt/app/conf/app.yml"} {
		if _, ok := tgt.Files[want]; !ok {
			t.Errorf("missing %q, files are %v", want, keys(tgt.Files))
		}
	}
}

// A destination whose own name is a prefix of a sibling must still work:
// over-tightening the guard would break legitimate extractions.
func Test_ExtractTar_AcceptsDestWithPrefixSibling(t *testing.T) {
	tgt := target.NewMemTarget()
	if err := extractTar(t.Context(), tgt, tarWith(t, "x"), "/opt/app"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := tgt.Files["/opt/app/x"]; !ok {
		t.Errorf("entry not written, files are %v", keys(tgt.Files))
	}
}

func assertNothingOutsideDest(t *testing.T, tgt *target.MemTarget, dest string) {
	t.Helper()
	for path := range tgt.Files {
		if !strings.HasPrefix(path, dest+"/") {
			t.Errorf("wrote %q outside %q", path, dest)
		}
	}
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
