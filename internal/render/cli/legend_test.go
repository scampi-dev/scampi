// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"reflect"
	"strings"
	"testing"
)

// structuralGlyphs are not states or plan marks a reader needs explained; they
// are spacing and punctuation that appear inside other entries. Listing them
// here is the claim that a reader never needs to look one up.
var structuralGlyphs = map[string]string{
	"bullet":        "list marker, carries no meaning of its own",
	"emDash":        "punctuation inside composed strings",
	"stepIndent":    "indentation, not a mark",
	"hint":          "labels the hint line, which names itself in words",
	"help":          "labels the help and code lines, which name themselves in words",
	"separator":     "shown as part of the plan boundary entry",
	"ellipsis":      "shown as part of the plan boundary entry",
	"stepKindSep":   "shown as part of the step header entry",
	"planStart":     "shown as part of the plan boundary entry",
	"planEnd":       "shown as part of the plan boundary entry",
	"stepStart":     "shown as part of the step header entry",
	"stepRail":      "shown as part of the op branch entries",
	"opBranch":      "shown as part of the op branch entries",
	"opLast":        "shown as part of the op branch entries",
	"parallelLabel": "shown as the group boundary entry",
}

// Test_Legend_ShowsEveryGlyph keeps `scampi legend` honest. The legend
// already reads glyph *values* from the live set, so those cannot drift, but
// nothing stopped a new glyph from never being explained. #521 added one
// (the code line) and the gap was invisible.
func Test_Legend_ShowsEveryGlyph(t *testing.T) {
	rendered := renderLegendText(t)

	v := reflect.ValueOf(fancyGlyphs)
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		if v.Field(i).Kind() != reflect.String {
			// The spinner is a frame list, not a mark on the page.
			continue
		}
		// String() rather than Interface(): the fields are unexported, and
		// Interface() refuses those even from inside the package.
		glyph := v.Field(i).String()

		if reason, structural := structuralGlyphs[name]; structural {
			if reason == "" {
				t.Errorf("structuralGlyphs[%q] has no reason", name)
			}
			continue
		}
		if glyph == "" {
			continue
		}
		if !strings.Contains(rendered, glyph) {
			t.Errorf(
				"glyph %q (%s) never appears in `scampi legend` - document it, or "+
					"add it to structuralGlyphs with the reason a reader never needs it",
				name, glyph,
			)
		}
	}
}

// Test_Legend_IncludesEveryState pins the state section specifically: these
// are the marks a user sees on every run, so an undescribed one is the worst
// case of this class.
func Test_Legend_IncludesEveryState(t *testing.T) {
	rendered := renderLegendText(t)
	for _, want := range []string{
		"change", "ok", "exec", "warn", "error", "fatal",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("legend does not name the %q state", want)
		}
	}
}

func renderLegendText(t *testing.T) string {
	t.Helper()

	var out strings.Builder
	c := New(Options{Stdout: &out, Stderr: &out}, nil)
	c.RenderLegend()
	if out.Len() == 0 {
		t.Fatal("RenderLegend wrote nothing")
	}
	return out.String()
}
