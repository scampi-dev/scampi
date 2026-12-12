// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/testkit"
)

func testCmd() *cli.Command {
	var testPath string

	return &cli.Command{
		Name:         "test",
		Usage:        "Run scampi test files",
		ArgsUsage:    "[path]",
		OnUsageError: onUsageError,
		Before:       requireMaxArgs(1),
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "path",
				Config:      cli.StringConfig{TrimSpace: true},
				Destination: &testPath,
			},
		},
		Action: func(ctx context.Context, _ *cli.Command) error {
			opts := mustGlobalOpts(ctx)
			store := diagnostic.NewInputStore()
			displ, cleanup := withDisplayer(ctx, opts, store)
			defer cleanup()

			pol := cliPolicy(opts)
			dctx := diagnostic.NewCtx(ctx, diagnostic.NewEmitter(pol, displ))
			ctl := controller.Posix{}

			files, err := findTestFiles(testPath)
			if err != nil {
				emitTestDiag(dctx, &testkit.TestError{
					Detail: err.Error(),
					Hint:   "test files must end in _test.scampi",
				})
				return cli.Exit("", exitUserError)
			}
			if len(files) == 0 {
				emitTestDiag(dctx, &testkit.TestError{
					Detail: "no test files found",
					Hint:   "test files must end in _test.scampi",
				})
				return cli.Exit("", exitUserError)
			}

			totalPassed, totalFailed := 0, 0

			for _, f := range files {
				passed, failed, err := runLangTestFile(dctx, f, ctl)
				if err != nil {
					// A typed diagnostic already says what is wrong, where,
					// and how to fix it. Flattening it into "fix the test
					// file" throws all of that away.
					raisable, isRaisable := errors.AsType[diagnostic.Raisable](err)
					switch {
					case errors.Is(err, diagnostic.ErrAlreadyRaised):
						// Reported at the production site already.
					case isRaisable:
						dctx.Raise(raisable)
					default:
						emitTestDiag(dctx, &testkit.TestError{
							Detail: err.Error(),
							Hint:   "fix the test file",
						})
					}
					totalFailed++
					continue
				}
				totalPassed += passed
				totalFailed += failed

				emitTestInfo(dctx, f, &testkit.TestSummary{
					Passed: passed,
					Failed: failed,
					File:   f,
				})
			}

			if totalFailed > 0 {
				return cli.Exit("", exitUserError)
			}
			return nil
		},
	}
}

// findTestFiles resolves the test path argument into a list of *_test.scampi files.
//
//   - ""             -> *_test.scampi in current dir
//   - "./..."        -> recursive from current dir
//   - "path/..."     -> recursive from path
//   - "path/to/dir"  -> *_test.scampi in that dir
//   - "file.scampi"  -> that specific file
func findTestFiles(arg string) ([]string, error) {
	if arg == "" {
		return filepath.Glob("*_test.scampi")
	}

	if strings.HasSuffix(arg, "/...") || arg == "./..." {
		root := strings.TrimSuffix(arg, "/...")
		if root == "." || root == "" {
			root = "."
		}
		return walkTestFiles(root)
	}

	info, err := os.Stat(arg)
	if err == nil && info.IsDir() {
		return filepath.Glob(filepath.Join(arg, "*_test.scampi"))
	}

	return []string{arg}, nil
}

func walkTestFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && path != root {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), "_test.scampi") {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func emitTestDiag(ctx diagnostic.Ctx, r diagnostic.Raisable) {
	ctx.Raise(r)
}

func emitTestInfo(ctx diagnostic.Ctx, _ string, r diagnostic.Raisable) {
	ctx.Raise(r)
}
