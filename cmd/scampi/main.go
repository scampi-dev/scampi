// SPDX-License-Identifier: GPL-3.0-only

// Package main defines the CLI surface of scampi.
//
// It wires user-facing commands to engine execution, diagnostics, and rendering.
// This package contains no execution semantics; it is responsible only for
// argument parsing, command dispatch, and process exit behavior.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	ossig "os/signal"
	"runtime/debug"
	"strings"

	"github.com/urfave/cli/v3"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/engine"
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/osutil"
	clir "scampi.dev/scampi/internal/render/cli"
	"scampi.dev/scampi/internal/secret"
	"scampi.dev/scampi/internal/signal"
	"scampi.dev/scampi/internal/spec"
)

var version = "v0.0.0-dev"

const (
	exitUserError = 1 // invalid config, failed plan, validation errors
	exitBug       = 2 // internal error / panic
)

type (
	ctxKey     string
	globalOpts struct {
		ascii     bool
		colorMode signal.ColorMode
		verbosity signal.Verbosity
	}
)

const (
	flagASCII     = "ascii"
	flagColor     = "color"
	flagVerbosity = "v"

	// Resolve options flags
	flagOnly    = "only"
	flagTargets = "targets"

	ctxGlobalOpts = ctxKey("globalOpts")
)

func main() {
	if err := startProfiling(os.Args); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(exitUserError)
	}

	ctx, cancel := context.WithCancel(context.Background())
	sigCh := make(chan os.Signal, 1)
	ossig.Notify(sigCh, osutil.MainContextSignals...)
	go func() {
		<-sigCh
		cancel() // cancels the run context; the engine unwinds on ctx.Done
		ossig.Stop(sigCh)
	}()

	if err := newRootCmd().Run(ctx, os.Args); err != nil {
		// Flag-parsing errors (missing value, unknown flag) are reported
		// to stderr by urfave/cli before returning. Exit cleanly so the
		// user sees only the library's message, not a scary "unhandled
		// error" trace.
		stopProfiling()
		if exitErr, ok := errors.AsType[cli.ExitCoder](err); ok {
			os.Exit(exitErr.ExitCode())
		}
		os.Exit(exitUserError)
	}
	stopProfiling()
}

// newRootCmd builds the root command tree. Extracted from main so smoke
// tests can drive every subcommand in-process (the binary-level tests in
// main_test.go cannot contribute coverage).
func newRootCmd() *cli.Command {
	return &cli.Command{
		Name: "scampi",
		// Matches README.md and the site. "task execution" described an
		// earlier, more imperative idea of what this is.
		Usage:                  "Declarative system convergence engine",
		Version:                version,
		HideVersion:            true,
		UseShortOptionHandling: true,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  flagASCII,
				Usage: "force ASCII output (disable fancy glyphs)",
			},
			&cli.StringFlag{
				Name:  flagColor,
				Value: "auto",
				Usage: "colorize output: auto, always, never",
				Validator: func(s string) error {
					switch strings.ToLower(s) {
					case "auto", "always", "never":
						return nil
					default:
						// bare-error: CLI flag validation, not reachable through engine
						return errs.Errorf("invalid --color value %q (expected auto, always, or never)", s)
					}
				},
			},
			&cli.BoolFlag{
				Name: flagVerbosity,
				// The ladder ends at -vv by design: quiet says whether it
				// converged, -v says why, -vv says how. Advertising -vvv
				// promised a level that does nothing.
				Usage: "increase verbosity: -v for why, -vv for how",
			},
			&cli.StringFlag{
				Name:  flagCPUProfile,
				Usage: "write CPU profile to `FILE` (pprof format)",
			},
			&cli.StringFlag{
				Name:  flagMemProfile,
				Usage: "write heap profile to `FILE` at exit (pprof format)",
			},
			&cli.StringFlag{
				Name:  flagTrace,
				Usage: "write execution trace to `FILE` (go tool trace)",
			},
		},
		Commands: []*cli.Command{
			fmtCmd(),
			planCmd(),
			checkCmd(),
			applyCmd(),
			inspectCmd(),
			testCmd(),
			secretsCmd(),
			legendCmd(),
			versionCmd(),
		},
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			ascii := cmd.Bool(flagASCII)
			verbosity := parseVerbosity(cmd)
			colorMode, err := parseColorMode(cmd)
			if err != nil {
				return nil, cli.Exit(err.Error(), exitUserError)
			}

			opts := globalOpts{
				ascii:     ascii,
				colorMode: colorMode,
				verbosity: verbosity,
			}

			ctx = context.WithValue(ctx, ctxGlobalOpts, opts)
			// Attach a redactor so any secret resolved during link
			// (via secrets.get) gets registered for output redaction.
			// Both engine.LoadConfig and newDisplayer pull it back
			// off the context. See #281.
			ctx = secret.WithRedactor(ctx, secret.NewRedactor())
			return ctx, nil
		},
	}
}

// Argument validation
// -----------------------------------------------------------------------------

func onUsageError(_ context.Context, cmd *cli.Command, err error, _ bool) error {
	_, _ = fmt.Fprintf(os.Stderr, "Incorrect Usage: %s\n\n", err)
	_ = cli.ShowSubcommandHelp(cmd)
	return cli.Exit("", exitUserError)
}

func requireMinArgs(n int) func(context.Context, *cli.Command) (context.Context, error) {
	return func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
		if cmd.Args().Len() < n {
			cli.ShowSubcommandHelpAndExit(cmd, exitUserError)
		}
		return ctx, nil
	}
}

func requireMaxArgs(n int) func(context.Context, *cli.Command) (context.Context, error) {
	return func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
		if cmd.Args().Len() > n {
			cli.ShowSubcommandHelpAndExit(cmd, exitUserError)
		}
		return ctx, nil
	}
}

func requireArgs(n int) func(context.Context, *cli.Command) (context.Context, error) {
	return func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
		if cmd.Args().Len() != n {
			cli.ShowSubcommandHelpAndExit(cmd, exitUserError)
		}
		return ctx, nil
	}
}

func requireArgsRange(lo, hi int) func(context.Context, *cli.Command) (context.Context, error) {
	return func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
		n := cmd.Args().Len()
		if n < lo || n > hi {
			cli.ShowSubcommandHelpAndExit(cmd, exitUserError)
		}
		return ctx, nil
	}
}

// Flag parsing
// -----------------------------------------------------------------------------

func parseColorMode(cmd *cli.Command) (signal.ColorMode, error) {
	s := cmd.String(flagColor)

	switch strings.ToLower(s) {
	case "auto":
		// NO_COLOR (https://no-color.org): present and non-empty disables.
		if os.Getenv("NO_COLOR") != "" {
			return signal.ColorNever, nil
		}
		return signal.ColorAuto, nil
	case "always":
		return signal.ColorAlways, nil
	case "never":
		return signal.ColorNever, nil
	default:
		// bare-error: CLI flag validation, not reachable through engine
		return 0, errs.Errorf("invalid --color value %q (expected auto, always, or never)", s)
	}
}

func parseVerbosity(cmd *cli.Command) signal.Verbosity {
	v := cmd.Count(flagVerbosity)

	switch {
	case v >= 2:
		return signal.VV
	case v == 1:
		return signal.V
	default:
		return signal.Quiet
	}
}

func mustGlobalOpts(ctx context.Context) globalOpts {
	return ctx.Value(ctxGlobalOpts).(globalOpts)
}

// Displayer
// -----------------------------------------------------------------------------

func newDisplayer(ctx context.Context, opts globalOpts, store *diagnostic.InputStore) diagnostic.Output {
	return clir.New(
		clir.Options{
			ColorMode:  opts.colorMode,
			Verbosity:  opts.verbosity,
			ForceASCII: opts.ascii,
			Redactor:   secret.FromContext(ctx),
		},
		store,
	)
}

// withDisplayer creates the output backend and returns a cleanup function that
// should be deferred. Output is written synchronously, so cleanup only recovers
// from panics. SIGINT is handled by cancelling the run context (see main).
func withDisplayer(ctx context.Context, opts globalOpts, store *diagnostic.InputStore) (diagnostic.Output, func()) {
	d := newDisplayer(ctx, opts, store)
	return d, func() {
		recoverAndReport(recover())
	}
}

// withStreamDisplayer creates the streaming output surface for check/apply: a
// channel-backed sink with a live region (the engine never blocks on rendering).
// The cleanup stops the consumer goroutine, draining buffered blocks and wiping
// the region even on the abort path, then recovers from panics.
func withStreamDisplayer(
	ctx context.Context,
	opts globalOpts,
	store *diagnostic.InputStore,
) (diagnostic.Output, func()) {
	c := newDisplayer(ctx, opts, store).(*clir.CLI)
	stream := clir.NewStream(c)
	return stream, func() {
		stream.Flush()
		recoverAndReport(recover())
	}
}

// cliPolicy returns the standard diagnostic policy for CLI commands.
// Verbosity is not part of it: render consumers read that from
// cli.Options. Special cases (inspect's --diff suppressing plan output)
// mutate the returned value before passing it to diagnostic.NewEmitter.
func cliPolicy(_ globalOpts) diagnostic.Policy {
	return diagnostic.Policy{}
}

// Resolve options
// -----------------------------------------------------------------------------

func resolveFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:  flagOnly,
			Usage: "filter to specific deploy blocks (comma-separated)",
		},
		&cli.StringFlag{
			Name:  flagTargets,
			Usage: "filter to specific targets (comma-separated)",
		},
	}
}

func parseResolveOpts(cmd *cli.Command) spec.ResolveOptions {
	opts := spec.ResolveOptions{}

	if s := cmd.String(flagOnly); s != "" {
		opts.DeployNames = splitComma(s)
	}
	if s := cmd.String(flagTargets); s != "" {
		opts.TargetNames = splitComma(s)
	}

	return opts
}

func splitComma(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

// Error handling
// -----------------------------------------------------------------------------

func handleEngineError(name string, err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[engine.AbortError](err); ok {
		return cli.Exit("", exitUserError)
	}
	if _, ok := errors.AsType[engine.CancelledError](err); ok {
		return cli.Exit("", exitUserError)
	}
	// The engine lets StepAbortedError out when a step's diagnostic did not
	// request a hard abort; the diagnostic has already been rendered, so
	// exit quietly like AbortError rather than panicking.
	if _, ok := errors.AsType[engine.StepAbortedError](err); ok {
		return cli.Exit("", exitUserError)
	}
	// A timeout the engine did not set itself carries no diagnostic of its
	// own, so its message is all the user gets.
	if to, ok := errors.AsType[engine.TimeoutError](err); ok {
		return cli.Exit(to.Error(), exitUserError)
	}
	panic(errs.BUG("engine.%s returned unexpected error: %w", name, err))
}

func recoverAndReport(r any) {
	if r == nil {
		return
	}

	// Always write to stderr, ignore all errors.
	// what should we do in a panic handler? die again? please.
	_println := func(a ...any) {
		_, _ = fmt.Fprintln(os.Stderr, a...)
	}

	_println()
	_println("[scampi] fatal internal error")
	_println()
	_println("This is a BUG in scampi, not in your configuration.")
	_println()
	_println("Please report this issue and include the information below:")
	_println("  https://github.com/scampi-dev/scampi/issues")
	_println()
	_println()
	_println("======  internal error  ======")

	switch v := r.(type) {
	case error:
		_println(v.Error())
	default:
		_println(v)
	}

	_println()
	_println("======    stack trace   ======")
	_println(string(debug.Stack()))

	// Hard exit with a distinct code for internal bugs
	stopProfiling()
	os.Exit(exitBug)
}
