// SPDX-License-Identifier: GPL-3.0-only

package template

import (
	"strings"
	"testing"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/render/template"
)

func renderedHint(t *testing.T, err DestDirMissingError) string {
	t.Helper()
	tmpl := event.TemplateOf(err.Diagnostic())
	hint, ok := template.Render(tmpl.HintField())
	if !ok {
		t.Fatal("hint rendered empty")
	}
	return hint
}

func Test_DestDirMissing_ReportsDirSteps(t *testing.T) {
	err := DestDirMissingError{
		Path:     "/tmp/scampi-test/mydir",
		DirSteps: []string{"/tmp/scampi-test/mydir2"},
	}

	want := "no dir step creates \"/tmp/scampi-test/mydir\"\n" +
		"dir steps in this deploy:\n" +
		"  - dir(path=\"/tmp/scampi-test/mydir2\")"
	if got := renderedHint(t, err); got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

func Test_DestDirMissing_ReportsGenericHint(t *testing.T) {
	err := DestDirMissingError{Path: "/tmp/scampi-test/mydir"}

	want := "create the destination directory before running this step"
	if got := renderedHint(t, err); got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

func Test_DestDirMissing_ReportsOrderingWhenDirStepExists(t *testing.T) {
	err := (DestDirMissingError{Path: "/srv/web"}).WithDirSteps([]string{"/srv/web", "/etc/app"})
	typed, ok := err.(DestDirMissingError)
	if !ok {
		t.Fatalf("expected DestDirMissingError, got %T", err)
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
