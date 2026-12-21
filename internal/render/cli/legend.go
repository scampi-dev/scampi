// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"fmt"
	"strings"

	"scampi.dev/scampi/internal/render/ansi"
	"scampi.dev/scampi/internal/render/layout"
)

type legendEntry struct {
	glyph string
	color ansi.ANSI
	label string
	desc  string
}

func (c *CLI) legendSection(header string, entries []legendEntry) []renderEvent {
	var events []renderEvent

	events = append(events, renderEvent{
		stream: streamOut,
		line:   c.formatter.fmtMsg(ansi.BrightBlack(), header),
	})
	events = append(events, renderEvent{stream: streamOut, line: ""})

	maxGlyphWidth := 0
	maxLabelWidth := 0
	for _, e := range entries {
		if w := layout.VisibleLen(c.formatter.fmtMsg(e.color, e.glyph)); w > maxGlyphWidth {
			maxGlyphWidth = w
		}
		if w := len(e.label); w > maxLabelWidth {
			maxLabelWidth = w
		}
	}

	for _, e := range entries {
		if e.glyph == "" && e.desc == "" {
			events = append(events, renderEvent{stream: streamOut, line: ""})
			continue
		}

		styled := c.formatter.fmtMsg(e.color, e.glyph)
		glyphPad := max(maxGlyphWidth-layout.VisibleLen(styled), 0)
		line := "  " + styled + strings.Repeat(" ", glyphPad)

		if e.label != "" {
			labelPad := max(maxLabelWidth-len(e.label), 0)
			line += "  " + c.formatter.fmtMsg(ansi.White(), e.label) + strings.Repeat(" ", labelPad)
		}

		if e.desc != "" {
			line += "  " + c.formatter.fmtMsg(ansi.White(), e.desc)
		}
		events = append(events, renderEvent{stream: streamOut, line: line})
	}

	return events
}

// RenderLegend prints the visual-language reference: every state glyph, the
// plan structure marks, and the color semantics. Reads the live glyph set, so
// a glyph's appearance cannot drift from its documentation; coverage is held
// by Test_Legend_ShowsEveryGlyph.
func (c *CLI) RenderLegend() {
	var events []renderEvent

	events = append(events, c.legendSection("STATE", []legendEntry{
		{c.glyphs.change, colStepFinishedChanged, "change", "system state was modified"},
		{c.glyphs.ok, colStepFinishedUnchanged, "ok", "already correct, no change needed"},
		{c.glyphs.exec, colOpExecChanged, "exec", "operation executed"},
		{c.glyphs.warn, colOpCheckUnknown, "warn", "non-fatal issue"},
		{c.glyphs.err, colOpExecFailed, "error", "operation failed"},
		{c.glyphs.fatal, colEngineFinishedFatal, "fatal", "unrecoverable failure"},
	})...)
	events = append(events, renderEvent{stream: streamOut, line: ""})

	planBoundary := fmt.Sprintf("%s %s %s", c.glyphs.planStart, c.glyphs.separator, c.glyphs.planEnd)
	stepHeader := fmt.Sprintf("%s [1] copy", c.glyphs.stepStart)
	opBranch := fmt.Sprintf("%s %s copy_file", c.glyphs.stepRail, c.glyphs.opBranch)
	opLast := fmt.Sprintf("%s %s ensure_mode", c.glyphs.stepRail, c.glyphs.opLast)
	collapsed := fmt.Sprintf("%s  [2] symlink", c.glyphs.stepStartCollapsed)

	events = append(events, c.legendSection("PLAN", []legendEntry{
		{planBoundary, colPlanRail, "", "plan boundary (wraps entire execution)"},
		{c.glyphs.planRail, colPlanRail, "", "plan rail (steps listed inside)"},
		{"", ansi.ANSI{}, "", ""},
		{stepHeader, colStepKind, "", "step start (step with ops)"},
		{opBranch, colOpHeader, "", "op branch"},
		{opLast, colOpHeader, "", "op branch (last)"},
		{c.glyphs.stepEnd, colStepRail, "", "step end"},
		{c.glyphs.stepStartNoOp, colStepRail, "", "step start (step with no ops)"},
		{"", ansi.ANSI{}, "", ""},
		{collapsed, colStepKind, "", "collapsed step (default verbosity)"},
		{"", ansi.ANSI{}, "", ""},
		{c.glyphs.depsArrow + " [N, ...]", colPlanDeps, "", "depends on step N (must complete first)"},
		{"current " + c.glyphs.arrow + " desired", colPlanDeps, "", "drift: what it is now, what it will become"},
		{c.glyphs.parallelTop, colPlanBracket, "", "parallel execution group"},
		{c.glyphs.parallelMid, colPlanBracket, "", ""},
		{c.glyphs.parallelBot, colPlanBracket, "", ""},
		{c.glyphs.parallelLabel, colPlanBracket, "", "group boundary (engine waits for all)"},
	})...)
	events = append(events, renderEvent{stream: streamOut, line: ""})

	if c.shouldUseColor() {
		events = append(events, c.legendSection("COLORS", []legendEntry{
			{"yellow", ansi.Yellow(), "", "mutation, system state changed"},
			{"green", ansi.Green(), "", "correct, no change needed"},
			{"red", ansi.Red(), "", "failure"},
			{"blue", ansi.Blue(), "", "engine and plan boundaries"},
			{"magenta", ansi.Magenta(), "", "plan structure"},
			{"cyan", ansi.Cyan(), "", "step context"},
			{"dim", ansi.BrightBlack().Dim(), "", "detail (higher verbosity)"},
		})...)
		events = append(events, renderEvent{stream: streamOut, line: ""})
	}

	c.commitRenderEvents(events)
}
