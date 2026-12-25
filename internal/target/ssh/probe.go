// SPDX-License-Identifier: GPL-3.0-only

package ssh

import (
	"context"
	"strings"

	"scampi.dev/scampi/internal/target"
)

// Target probing
// -----------------------------------------------------------------------------
//
// Every fact Create needs about a host is a side-effect-free read, so one
// script answers all of them in a single round trip instead of eight or more
// (#558). The detection logic itself is untouched: probeResult replays the
// recorded exit codes to svcmgr.Detect, ctrmgr.Detect and DetectEscalation,
// which keeps their ordering and preference rules as the only definition of
// what a backend is.
//
// An unrecorded command falls through to the live runner, so adding a probe
// to one of those functions without extending the script costs a round trip
// rather than returning a wrong answer.

// probedCommands are the tools whose presence the script reports. Order is
// irrelevant here; the Detect functions impose their own preference.
var probedCommands = []string{
	"systemctl", "rc-service", "launchctl",
	"docker", "podman", "nerdctl", "finch",
	"sudo", "doas",
}

// containerRuntimes and escalateTools mirror the candidate lists in
// ctrmgr.Detect and posix.DetectEscalation. The script follows the same
// first-match-wins walk, so the second-level probe runs for the same
// candidate those functions will ask about.
var (
	containerRuntimes = []string{"docker", "podman", "nerdctl", "finch"}
	escalateTools     = []string{"sudo", "doas"}
)

// probeScript reports kernel, uid, which tools exist, whether the first
// container runtime answers `info`, and whether the first escalation tool
// escalates without a password. The os-release section is last and
// unterminated: everything after the marker is file content, which avoids
// having to escape or delimit it.
const probeScript = `k=$(uname -s); echo "k=$k"
echo "u=$(id -u)"
for c in systemctl rc-service launchctl docker podman nerdctl finch sudo doas; do
  command -v "$c" >/dev/null 2>&1 && echo "c=$c"
done
for c in docker podman nerdctl finch; do
  if command -v "$c" >/dev/null 2>&1; then
    "$c" info >/dev/null 2>&1 && echo "i=$c"
    break
  fi
done
for t in sudo doas; do
  if command -v "$t" >/dev/null 2>&1; then
    "$t" -n true >/dev/null 2>&1 && echo "n=$t"
    break
  fi
done
if [ -r /etc/os-release ]; then
  echo "r="
  cat /etc/os-release
fi`

const osReleaseMarker = "r="

type probeResult struct {
	kernel    string
	uid       string
	osRelease []byte
	// codes maps a command string to the exit code it would have returned,
	// keyed exactly as the Detect functions spell it.
	codes map[string]int
}

// probe runs the script and parses its output. A failure to run leaves the
// caller on the sequential path, which is slower but identical in outcome.
func probe(ctx context.Context, run target.Command) (*probeResult, bool) {
	result, err := run.RunCommand(ctx, probeScript)
	if err != nil || result.ExitCode != 0 {
		return nil, false
	}
	return parseProbe(result.Stdout), true
}

func parseProbe(stdout string) *probeResult {
	p := &probeResult{codes: map[string]int{}}

	present := map[string]bool{}
	var infoOK, escalateOK string

	body := stdout
	if i := strings.Index(stdout, "\n"+osReleaseMarker+"\n"); i >= 0 {
		body = stdout[:i+1]
		p.osRelease = []byte(stdout[i+len("\n"+osReleaseMarker+"\n"):])
	}

	for line := range strings.SplitSeq(body, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch key {
		case "k":
			p.kernel = value
		case "u":
			p.uid = value
		case "c":
			present[value] = true
		case "i":
			infoOK = value
		case "n":
			escalateOK = value
		}
	}

	for _, c := range probedCommands {
		p.codes["command -v "+c] = exitFor(present[c])
	}
	for _, c := range containerRuntimes {
		p.codes[c+" info >/dev/null 2>&1"] = exitFor(c == infoOK)
	}
	for _, t := range escalateTools {
		p.codes[t+" -n true"] = exitFor(t == escalateOK)
	}
	// newLaunchctl's two probes. It reads exit codes only, so `id -u`
	// succeeding is the whole answer it gets from the second one.
	p.codes["test $(id -u) -ne 0"] = exitFor(p.uid != "0")
	p.codes["id -u"] = 0

	return p
}

func exitFor(ok bool) int {
	if ok {
		return 0
	}
	return 1
}

// codeRunner adapts the recorded exit codes to the runner svcmgr.Detect and
// ctrmgr.Detect take, falling back to a live round trip for anything the
// script did not answer.
func (p *probeResult) codeRunner(ctx context.Context, live target.Command) func(string) (int, error) {
	return func(cmd string) (int, error) {
		if code, ok := p.codes[cmd]; ok {
			return code, nil
		}
		result, err := live.RunCommand(ctx, cmd)
		if err != nil {
			return -1, err
		}
		return result.ExitCode, nil
	}
}

// commandRunner is the same replay for posix.DetectEscalation, which wants a
// full CommandResult rather than an exit code.
func (p *probeResult) commandRunner(live target.Command) func(context.Context, string) (target.CommandResult, error) {
	return func(ctx context.Context, cmd string) (target.CommandResult, error) {
		if code, ok := p.codes[cmd]; ok {
			return target.CommandResult{ExitCode: code}, nil
		}
		return live.RunCommand(ctx, cmd)
	}
}
