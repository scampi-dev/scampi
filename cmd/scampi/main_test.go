// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "scampi-cli-test-")
	if err != nil {
		panic(err)
	}

	binary = filepath.Join(dir, "scampi")
	out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(dir)
		panic("go build failed: " + string(out))
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// run executes the binary with args and returns combined stderr+stdout and exit code.
func run(args ...string) (output string, exitCode int) {
	cmd := exec.Command(binary, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return string(out), exitErr.ExitCode()
		}
		return string(out), -1
	}
	return string(out), 0
}

func Test_UsageError_ShowsRootHelpOnGlobalFlag(t *testing.T) {
	out, code := run("--color")

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(out, "Incorrect Usage") {
		t.Errorf("expected 'Incorrect Usage' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "--color") {
		t.Errorf("expected '--color' in output, got:\n%s", out)
	}
	// Global flag error should show root help with command list.
	if !strings.Contains(out, "COMMANDS") {
		t.Errorf("expected root help (COMMANDS) in output, got:\n%s", out)
	}
}

func Test_UsageError_ShowsSubcommandHelpOnFlag(t *testing.T) {
	out, code := run("inspect", "--only")

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(out, "Incorrect Usage") {
		t.Errorf("expected 'Incorrect Usage' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "--only") {
		t.Errorf("expected '--only' in output, got:\n%s", out)
	}
	// Subcommand flag error should show subcommand help with OPTIONS.
	if !strings.Contains(out, "OPTIONS") {
		t.Errorf("expected subcommand help (OPTIONS) in output, got:\n%s", out)
	}
	// Should mention the subcommand name.
	if !strings.Contains(out, "scampi inspect") {
		t.Errorf("expected 'scampi inspect' in output, got:\n%s", out)
	}
}

func Test_UsageError_RejectsInvalidColorValue(t *testing.T) {
	out, code := run("--color", "bogus")

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(out, "Incorrect Usage") {
		t.Errorf("expected 'Incorrect Usage' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "bogus") {
		t.Errorf("expected 'bogus' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "auto, always, or never") {
		t.Errorf("expected valid values hint in output, got:\n%s", out)
	}
}

func Test_UsageError_RejectsSubcommandAsColorValue(t *testing.T) {
	// --color with space-separated value that happens to be a subcommand name.
	// The validator should reject "apply" as a color value.
	out, code := run("--color", "apply")

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(out, "Incorrect Usage") {
		t.Errorf("expected 'Incorrect Usage' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "apply") {
		t.Errorf("expected 'apply' in output, got:\n%s", out)
	}
}

func Test_UsageError_ShowsHelpForResolveFlags(t *testing.T) {
	// Verify all resolve flags show help on missing value.
	for _, tt := range []struct {
		cmd  string
		flag string
	}{
		{"apply", "--only"},
		{"apply", "--targets"},
		{"apply", "--env"},
		{"check", "--only"},
		{"plan", "--targets"},
	} {
		t.Run(tt.cmd+"/"+tt.flag, func(t *testing.T) {
			out, code := run(tt.cmd, tt.flag)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if !strings.Contains(out, "Incorrect Usage") {
				t.Errorf("expected 'Incorrect Usage' in output, got:\n%s", out)
			}
			// Should show the subcommand's help, not just the error.
			if !strings.Contains(out, "OPTIONS") {
				t.Errorf("expected subcommand help (OPTIONS) in output, got:\n%s", out)
			}
		})
	}
}

func Test_UsageError_AllowsValidUsage(t *testing.T) {
	// legend has no required args or flags - should succeed.
	out, code := run("legend")
	if code != 0 {
		t.Errorf("exit code = %d, want 0; output:\n%s", code, out)
	}
}

func Test_UsageError_AllowsValidColorFlag(t *testing.T) {
	// --color=never with a working subcommand should succeed.
	out, code := run("--color=never", "legend")
	if code != 0 {
		t.Errorf("exit code = %d, want 0; output:\n%s", code, out)
	}
}

// Color resolution
// -----------------------------------------------------------------------------

// runEnv executes the binary with extra environment variables appended.
func runEnv(env []string, args ...string) string {
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), env...)
	out, _ := cmd.CombinedOutput()
	return string(out)
}

func Test_NoColor_ExplicitAlwaysWins(t *testing.T) {
	out := runEnv([]string{"NO_COLOR=1"}, "--color", "always", "legend")
	if !strings.Contains(out, "\x1b[") {
		t.Errorf("--color always must outrank NO_COLOR, got uncolored output:\n%s", out)
	}
}

func Test_NoColor_AutoStaysUncolored(t *testing.T) {
	out := runEnv([]string{"NO_COLOR=1"}, "legend")
	if strings.Contains(out, "\x1b[") {
		t.Errorf("NO_COLOR under the auto default must not color, got:\n%s", out)
	}
}

// CLI fuzzing
// -----------------------------------------------------------------------------

func FuzzCLI(f *testing.F) {
	// ---- Seeds: real, high-value starting points ----
	seeds := []string{
		// bare flags missing values
		"--color",
		"--ascii",
		"-v",
		"-vvvv",

		// invalid flag values
		"--color bogus",
		"--color=",
		"--color=bogus",

		// flag eats subcommand
		"--color apply",
		"--color check",
		"--color inspect",

		// subcommand flags missing values
		"inspect --step",
		"apply --only",
		"apply --targets",
		"apply --only=foo --targets=bar",
		"check --only",

		// unknown flags
		"--nope",
		"apply --nope",
		"inspect --nope",

		// subcommand with no args (where args required)
		"apply",
		"check",
		"inspect",
		"plan",

		// subcommand with too many args
		"inspect one two",

		// working commands (should exit 0)
		"legend",
		"--color=never legend",
		"--ascii legend",
		"-v legend",
		"version",

		// nonsense
		"",
		"   ",
		"\U0001F389",
		"apply --only=foo --targets=bar nonexistent.scampi",
	}

	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		args := strings.Fields(input)

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, binary, args...)
		out, err := cmd.CombinedOutput()

		if err != nil {
			if ctx.Err() != nil {
				t.Fatalf("TIMEOUT on args %q", input)
			}
			if exitErr, ok := err.(*exec.ExitError); ok {
				// Exit 1 (user error) is expected for bad input.
				// Exit 2 (internal bug / panic) must never happen.
				if exitErr.ExitCode() == 2 {
					t.Fatalf("PANIC (exit 2) on args %q:\n%s", input, out)
				}
				return
			}
		}
	})
}

// exitPanic is raised by the cli.OsExiter stub installed by runRoot:
// urfave/cli exits the process directly on arg-validation failures
// (ShowSubcommandHelpAndExit), so in-process tests intercept the exit
// instead of dying.
type exitPanic struct{ code int }

var runRootActive atomic.Bool

// runRoot drives the real command tree in-process and returns what a
// shell user would see: combined stdout, stderr, exit code, and the
// error (if any) Run returned. os.Stdout/os.Stderr and cli.OsExiter are
// process-global; runRoot enforces serial use with an atomic guard so any
// accidental t.Parallel() caller fails immediately instead of corrupting
// captured output.
func runRoot(t *testing.T, args ...string) (stdout, stderr string, code int, runErr error) {
	t.Helper()

	if !runRootActive.CompareAndSwap(false, true) {
		t.Fatal("runRoot cannot be called concurrently; callers must not use t.Parallel()")
	}
	defer runRootActive.Store(false)

	root := newRootCmd()
	root.ExitErrHandler = func(context.Context, *cli.Command, error) {}

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	root.Writer = outW
	root.ErrWriter = errW

	var outBuf, errBuf bytes.Buffer
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(&outBuf, outR); done <- struct{}{} }()
	go func() { _, _ = io.Copy(&errBuf, errR); done <- struct{}{} }()

	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW

	oldExiter := cli.OsExiter
	cli.OsExiter = func(c int) { panic(exitPanic{code: c}) }

	func() {
		defer func() {
			if r := recover(); r != nil {
				if ep, ok := r.(exitPanic); ok {
					code = ep.code
					return
				}
				panic(r)
			}
		}()
		runErr = root.Run(t.Context(), append([]string{"scampi"}, args...))
	}()

	cli.OsExiter = oldExiter
	os.Stdout, os.Stderr = origOut, origErr
	_ = outW.Close()
	_ = errW.Close()
	<-done
	<-done
	_ = outR.Close()
	_ = errR.Close()

	if runErr != nil && code == 0 {
		if ec, ok := errors.AsType[cli.ExitCoder](runErr); ok {
			code = ec.ExitCode()
		} else {
			code = 1
		}
		if code == 0 {
			code = 1
		}
	}

	return outBuf.String(), errBuf.String(), code, runErr
}
