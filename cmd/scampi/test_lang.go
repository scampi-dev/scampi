// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/engine"
	"scampi.dev/scampi/internal/lang/eval"
	"scampi.dev/scampi/internal/linker"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/testkit"
)

// runLangTestFile runs a single scampi test file end-to-end:
// link -> resolve -> apply against mock targets -> verify each
// registered mock against its declared `expect` field. Mismatches
// turn into TestFail diagnostics; clean apply + clean verify counts
// as one passing test per mock entry. Designed to mirror runTestFile
// (the legacy evaluation path) so the per-file dispatch in test.go
// can call either one transparently.
func runLangTestFile(
	ctx diagnostic.Ctx,
	testPath string,
	ctl controller.Controller,
) (passed, failed int, err error) {
	tests := testkit.NewTestRegistry()
	reg := testkit.NewEngineRegistry(engine.NewRegistry(), tests)

	cfg, err := linker.LoadConfig(ctx, testPath, ctl, reg)
	if err != nil {
		return 0, 0, err
	}

	resolved, err := engine.ResolveMultiple(cfg, spec.ResolveOptions{})
	if err != nil {
		return 0, 0, err
	}

	for _, rc := range resolved {
		e, engineErr := engine.New(ctx, ctl, rc)
		if engineErr != nil {
			return 0, 0, engineErr
		}
		if _, applyErr := e.Apply(ctx); applyErr != nil {
			e.Close()
			return 0, 0, applyErr
		}
		e.Close()
	}

	// A mock no deploy references is never Created, so nothing ever
	// registered it and the verify loop below cannot see it. Silently
	// skipping its expectations means a typo in a targets list disables a
	// test's assertions while the run still reports passed.
	ran := make(map[string]bool, len(tests.MemTargets()))
	for _, entry := range tests.MemTargets() {
		ran[entry.Name] = true
	}
	for name, declared := range cfg.Targets {
		mock, ok := declared.Config.(*testkit.MemTargetConfig)
		if !ok || ran[name] {
			continue
		}
		if _, hasExpect := mock.Expect.(*eval.StructVal); !hasExpect {
			continue
		}
		failed++
		ctx.Raise(&testkit.UnusedMockError{Name: name})
	}

	// Verify each registered mock against its declared expect.
	// Each mock counts as one logical test: clean verify = pass,
	// any mismatches = fail (with one diagnostic per mismatch so
	// the user sees every problem in one run).
	for _, entry := range tests.MemTargets() {
		mismatches := testkit.VerifyMemTarget(entry.Expect, entry.Mock)
		if len(mismatches) == 0 {
			passed++
			continue
		}
		failed++
		for _, m := range mismatches {
			ctx.Raise(&testkit.TestFail{
				Description: entry.Name + ": " + m.Key,
				Expected:    m.Matcher,
				Actual:      m.Reason,
			})
		}
	}

	return passed, failed, nil
}
