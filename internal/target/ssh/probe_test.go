// SPDX-License-Identifier: GPL-3.0-only

package ssh

import (
	"context"
	"testing"

	"scampi.dev/scampi/internal/target"
	"scampi.dev/scampi/internal/target/ctrmgr"
	"scampi.dev/scampi/internal/target/svcmgr"
)

// liveCounter records what the replay runners could not answer, which is the
// thing worth asserting: a fall-through is correct but costs the round trip
// the probe exists to remove.
type liveCounter struct {
	cmds []string
}

func (l *liveCounter) RunCommand(_ context.Context, cmd string) (target.CommandResult, error) {
	l.cmds = append(l.cmds, cmd)
	return target.CommandResult{}, nil
}

func (l *liveCounter) RunPrivileged(ctx context.Context, cmd string) (target.CommandResult, error) {
	return l.RunCommand(ctx, cmd)
}

const debianProbe = `k=Linux
u=0
c=systemctl
c=docker
c=sudo
i=docker
r=
PRETTY_NAME="Debian GNU/Linux 12 (bookworm)"
ID=debian
VERSION_CODENAME=bookworm
`

func Test_ParseProbe_ExtractsEveryField(t *testing.T) {
	p := parseProbe(debianProbe)

	if p.kernel != "Linux" {
		t.Errorf("kernel = %q, want Linux", p.kernel)
	}
	if p.uid != "0" {
		t.Errorf("uid = %q, want 0", p.uid)
	}
	if got := target.ResolveLinuxPlatform(p.osRelease); got.Platform != target.PlatformDebian {
		t.Errorf("platform = %v, want debian - os-release section parsed as %q", got.Platform, p.osRelease)
	}
}

func Test_ParseProbe_AnswersDetectWithoutRoundTrips(t *testing.T) {
	p := parseProbe(debianProbe)
	live := &liveCounter{}
	run := p.codeRunner(t.Context(), live)

	if svc := svcmgr.Detect(run); svc == nil || svc.Name() != "systemd" {
		t.Errorf("svc backend = %v, want systemd", svc)
	}
	ctr := ctrmgr.Detect(run)
	if ctr == nil || ctr.Name() != "docker" {
		t.Fatalf("ctr backend = %v, want docker", ctr)
	}
	if ctr.NeedsRoot {
		t.Error("docker answered info, so NeedsRoot must be false")
	}
	if len(live.cmds) != 0 {
		t.Errorf("detection fell through to the target for %v", live.cmds)
	}
}

func Test_ParseProbe_ReportsMissingTools(t *testing.T) {
	// Absence is the common case for most probed tools, so it has to be a
	// recorded answer rather than an unrecorded one.
	p := parseProbe("k=Linux\nu=1000\nc=rc-service\n")
	live := &liveCounter{}
	run := p.codeRunner(t.Context(), live)

	if svc := svcmgr.Detect(run); svc == nil || svc.Name() != "openrc" {
		t.Errorf("svc backend = %v, want openrc", svc)
	}
	if ctr := ctrmgr.Detect(run); ctr != nil {
		t.Errorf("ctr backend = %v, want none", ctr)
	}
	if len(live.cmds) != 0 {
		t.Errorf("detection fell through to the target for %v", live.cmds)
	}
}

func Test_ParseProbe_FallsBackForUnrecordedCommands(t *testing.T) {
	p := parseProbe(debianProbe)
	live := &liveCounter{}
	run := p.codeRunner(t.Context(), live)

	if _, err := run("command -v some-new-thing"); err != nil {
		t.Fatalf("fallback: %v", err)
	}
	if len(live.cmds) != 1 || live.cmds[0] != "command -v some-new-thing" {
		t.Errorf("live.cmds = %v, want the one unrecorded command", live.cmds)
	}
}
