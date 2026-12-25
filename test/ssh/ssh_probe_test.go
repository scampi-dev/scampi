// SPDX-License-Identifier: GPL-3.0-only

package ssh

import (
	"strings"
	"testing"

	"scampi.dev/scampi/internal/target"
	"scampi.dev/scampi/test/harness"
)

// Create coalesces its detection into one probe script (#558). These tests
// check the probe against the container itself rather than against the
// sequential code path: the question is whether each field still says what
// the host actually reports, which is what breaks if the script drifts.

func Test_SSH_DetectsInOneRoundTrip(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	// The number that #558 is about. Create ran nothing but the probe, so
	// anything above one means a detection path fell through to the host
	// and the script needs extending, not that the answer is wrong.
	if got := tgt.Stats().CommandsRun; got != 1 {
		t.Errorf("Create ran %d commands, want 1 - a probe fell through to the host", got)
	}
}

func Test_SSH_DetectsPlatformFromProbe(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	kernel, err := tgt.RunCommand(t.Context(), "uname -s")
	if err != nil {
		t.Fatalf("uname: %v", err)
	}
	want := target.ParseKernel(strings.TrimSpace(kernel.Stdout))
	if strings.TrimSpace(kernel.Stdout) == "Linux" {
		osRelease, err := tgt.ReadFile(t.Context(), "/etc/os-release")
		if err != nil {
			t.Fatalf("read os-release: %v", err)
		}
		want = target.ResolveLinuxPlatform(osRelease).Platform
	}

	if tgt.OSInfo.Platform != want {
		t.Errorf("probed platform = %v, host reports %v", tgt.OSInfo.Platform, want)
	}
	if tgt.PkgBackend == nil {
		t.Error("no pkg backend for a platform the host identified")
	}
}

func Test_SSH_DetectsBackendsFromProbe(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	present := func(cmd string) bool {
		t.Helper()
		result, err := tgt.RunCommand(t.Context(), "command -v "+cmd)
		if err != nil {
			t.Fatalf("command -v %s: %v", cmd, err)
		}
		return result.ExitCode == 0
	}

	svcName := ""
	if tgt.SvcBackend != nil {
		svcName = tgt.SvcBackend.Name()
	}
	switch {
	case present("systemctl"):
		if svcName != "systemd" {
			t.Errorf("svc backend = %q, host has systemctl", svcName)
		}
	case present("rc-service"):
		if svcName != "openrc" {
			t.Errorf("svc backend = %q, host has rc-service", svcName)
		}
	default:
		if svcName != "" && svcName != "launchctl" {
			t.Errorf("svc backend = %q, host has no init tool scampi knows", svcName)
		}
	}

	ctrName := ""
	if tgt.CtrBackend != nil {
		ctrName = tgt.CtrBackend.Name()
	}
	if ctrName != "" && !present(ctrName) {
		t.Errorf("ctr backend = %q but the host does not have it", ctrName)
	}
}

func Test_SSH_DetectsEscalationFromProbe(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	uid, err := tgt.RunCommand(t.Context(), "id -u")
	if err != nil {
		t.Fatalf("id -u: %v", err)
	}
	wantRoot := strings.TrimSpace(uid.Stdout) == "0"
	if tgt.IsRoot != wantRoot {
		t.Errorf("IsRoot = %v, host uid is %q", tgt.IsRoot, strings.TrimSpace(uid.Stdout))
	}

	if wantRoot {
		if tgt.EscalateReason != target.EscalateRoot {
			t.Errorf("EscalateReason = %v, want EscalateRoot for a root session", tgt.EscalateReason)
		}
		return
	}
	if tgt.Escalate != "" {
		result, err := tgt.RunCommand(t.Context(), tgt.Escalate+" -n true")
		if err != nil {
			t.Fatalf("%s -n true: %v", tgt.Escalate, err)
		}
		if result.ExitCode != 0 {
			t.Errorf("Escalate = %q but it does not escalate without a password", tgt.Escalate)
		}
	}
}
