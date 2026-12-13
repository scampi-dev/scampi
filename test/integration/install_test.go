// SPDX-License-Identifier: GPL-3.0-only

package integration

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const installTag = "v9.9.9-installtest"

// installServer serves the two GitHub endpoints the installer reads plus the
// release assets. latestFound=false reproduces a repo whose only releases are
// prereleases, where /releases/latest 404s and the list endpoint answers.
func installServer(t *testing.T, latestFound bool) (*httptest.Server, string) {
	t.Helper()

	asset := fmt.Sprintf("scampi-%s-%s", runtime.GOOS, runtime.GOARCH)
	binary := "#!/bin/sh\necho " + installTag + "\n"
	sum := sha256.Sum256([]byte(binary))
	sums := hex.EncodeToString(sum[:]) + "  " + asset + "\n"

	// Pretty-printed exactly as the real API returns it: a space after the
	// colon. That space is what issue #544 tripped over.
	body := "{\n  \"tag_name\": \"" + installTag + "\"\n}\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		if !latestFound {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprint(w, body)
	})
	mux.HandleFunc("/releases", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "[\n"+body+"]\n")
	})
	mux.HandleFunc("/dl/"+installTag+"/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, sums)
	})
	mux.HandleFunc("/dl/"+installTag+"/"+asset, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, binary)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, asset
}

func runInstaller(t *testing.T, srv *httptest.Server, dest string) (string, error) {
	t.Helper()

	script, err := filepath.Abs("../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("sh", script, "-d", dest)
	cmd.Env = append(os.Environ(),
		"SCAMPI_INSTALL_API="+srv.URL,
		"SCAMPI_INSTALL_DL="+srv.URL+"/dl",
		"NO_COLOR=1",
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Test_Installer_ResolvesSpacedTagName pins the parse against the API's real
// formatting. The installer shipped a pattern with no whitespace class, so
// every run ended at "could not determine latest version".
func Test_Installer_ResolvesSpacedTagName(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not available")
	}

	for _, tc := range []struct {
		name        string
		latestFound bool
	}{
		{"latest endpoint answers", true},
		{"only prereleases, latest 404s", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := installServer(t, tc.latestFound)
			dest := t.TempDir()

			out, err := runInstaller(t, srv, dest)
			if err != nil {
				t.Fatalf("installer failed: %v\n%s", err, out)
			}
			if !strings.Contains(out, installTag) {
				t.Errorf("version %s not reported\n%s", installTag, out)
			}

			installed := filepath.Join(dest, "scampi")
			info, serr := os.Stat(installed)
			if serr != nil {
				t.Fatalf("nothing installed at %s: %v\n%s", installed, serr, out)
			}
			if info.Mode().Perm()&0o111 == 0 {
				t.Errorf("installed binary is not executable: %v", info.Mode().Perm())
			}
		})
	}
}

// Test_Installer_RejectsChecksumMismatch guards the other half of the download
// path: a wrong SHA256SUMS entry must abort instead of installing.
func Test_Installer_RejectsChecksumMismatch(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not available")
	}

	asset := fmt.Sprintf("scampi-%s-%s", runtime.GOOS, runtime.GOARCH)
	body := "{\n  \"tag_name\": \"" + installTag + "\"\n}\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, body)
	})
	mux.HandleFunc("/dl/"+installTag+"/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, strings.Repeat("0", 64)+"  "+asset+"\n")
	})
	mux.HandleFunc("/dl/"+installTag+"/"+asset, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "not the binary you signed for")
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	dest := t.TempDir()
	out, err := runInstaller(t, srv, dest)
	if err == nil {
		t.Fatalf("installer accepted a mismatched checksum\n%s", out)
	}
	if !strings.Contains(out, "checksum mismatch") {
		t.Errorf("abort did not name the checksum mismatch\n%s", out)
	}
	if _, serr := os.Stat(filepath.Join(dest, "scampi")); serr == nil {
		t.Error("binary was installed despite the checksum mismatch")
	}
}
