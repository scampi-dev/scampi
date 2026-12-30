// SPDX-License-Identifier: GPL-3.0-only

package integration

import (
	"strings"
	"testing"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/target"
	"scampi.dev/scampi/test/harness"

	rendertmpl "scampi.dev/scampi/internal/render/template"
)

// checkDestDirHint runs a check-only pass over cfgStr and returns the
// rendered hint of the first diagnostic with the given template ID.
// The check must abort - a missing destination directory with no dir
// step creating it is the scenario under test.
func checkDestDirHint(t *testing.T, cfgStr, wantID string, ctlFiles map[string]string) string {
	t.Helper()

	ctl := controller.NewMem()
	for path, content := range ctlFiles {
		ctl.Files[path] = []byte(content)
	}
	tgt := target.NewMemTarget()

	rec := &harness.RecordingDisplayer{}
	em := diagnostic.NewEmitter(diagnostic.Policy{}, rec)
	store := diagnostic.NewInputStore()

	e, err := loadAndResolve(t, cfgStr, ctl, tgt, em, store)
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	defer e.Close()

	if _, err := e.Check(diagnostic.NewCtx(t.Context(), em)); err == nil {
		t.Fatalf("expected check to abort on missing destination directory, got nil\n%s", rec)
	}

	for _, d := range rec.Diagnostics {
		tmpl := event.TemplateOf(d)
		if string(tmpl.ID) == wantID {
			hint, _ := rendertmpl.Render(tmpl.HintField())
			return strings.TrimSpace(hint)
		}
	}
	t.Fatalf("expected diagnostic %q, got: %s", wantID, rec)
	return ""
}

func Test_Copy_ReportsDirStepsForMissingDestDir(t *testing.T) {
	cfgStr := `
module main
import "std"
import "std/posix"
import "std/local"

let host = local.target { name = "local" }

std.deploy(name = "test", targets = [host]) {
  posix.dir {
    desc = "app dir"
    path = "/tmp/scampi-test/mydir2"
  }
  posix.copy {
    desc = "copy to missing dir"
    src = std.inline { content = "hello" }
    dest = "/tmp/scampi-test/mydir/out.txt"
    perm = "0644"
    owner = "testuser"
    group = "testgroup"
  }
}
`
	hint := checkDestDirHint(t, cfgStr, "step.copy.DestDirMissing", map[string]string{
		"/tmp/src.txt": "hello",
	})

	want := "no dir step creates \"/tmp/scampi-test/mydir\"\n" +
		"dir steps in this deploy:\n" +
		"  - dir(path=\"/tmp/scampi-test/mydir2\")"
	if hint != want {
		t.Errorf("hint = %q, want %q", hint, want)
	}
}

func Test_Template_ReportsDirStepsForMissingDestDir(t *testing.T) {
	cfgStr := `
module main
import "std"
import "std/posix"
import "std/local"

let host = local.target { name = "local" }

std.deploy(name = "test", targets = [host]) {
  posix.dir {
    desc = "app dir"
    path = "/tmp/scampi-test/mydir2"
  }
  posix.template {
    desc = "template to missing dir"
    src = std.inline { content = "hello" }
    dest = "/tmp/scampi-test/mydir/out.txt"
    perm = "0644"
    owner = "testuser"
    group = "testgroup"
  }
}
`
	hint := checkDestDirHint(t, cfgStr, "step.template.DestDirMissing", nil)

	want := "no dir step creates \"/tmp/scampi-test/mydir\"\n" +
		"dir steps in this deploy:\n" +
		"  - dir(path=\"/tmp/scampi-test/mydir2\")"
	if hint != want {
		t.Errorf("hint = %q, want %q", hint, want)
	}
}

func Test_Copy_ReportsGenericHintForMissingDestDir(t *testing.T) {
	cfgStr := `
module main
import "std"
import "std/posix"
import "std/local"

let host = local.target { name = "local" }

std.deploy(name = "test", targets = [host]) {
  posix.copy {
    desc = "copy to missing dir"
    src = std.inline { content = "hello" }
    dest = "/tmp/scampi-test/mydir/out.txt"
    perm = "0644"
    owner = "testuser"
    group = "testgroup"
  }
}
`
	hint := checkDestDirHint(t, cfgStr, "step.copy.DestDirMissing", map[string]string{
		"/tmp/src.txt": "hello",
	})

	want := "create the destination directory before running this step"
	if hint != want {
		t.Errorf("hint = %q, want %q", hint, want)
	}
}
