// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"

	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/render/ansi"
	"scampi.dev/scampi/internal/render/template"
	"scampi.dev/scampi/internal/secret"
	"scampi.dev/scampi/internal/spec"
)

type snippet struct {
	filename string
	line     int
	startCol int
	endCol   int
	text     string
	ok       bool
}

type formatter struct {
	glyphs   glyphSet
	useColor bool
	store    *diagnostic.InputStore
	redactor *secret.Redactor
}

func newFormatter(glyphs glyphSet, useColor bool, store *diagnostic.InputStore, redactor *secret.Redactor) *formatter {
	return &formatter{glyphs: glyphs, useColor: useColor, store: store, redactor: redactor}
}

// redact returns s with any registered secret values replaced by the
// redactor's mask. A nil formatter or nil redactor returns s unchanged.
func (f *formatter) redact(s string) string {
	if f == nil {
		return s
	}
	return f.redactor.Redact(s)
}

func (f *formatter) fmtMsg(color ansi.ANSI, msg string) string {
	var buf strings.Builder
	f.fmtMsgTo(&buf, color, msg)
	return buf.String()
}

func (f *formatter) fmtfMsg(color ansi.ANSI, format string, args ...any) string {
	var buf strings.Builder
	f.fmtfMsgTo(&buf, color, format, args...)
	return buf.String()
}

func (f *formatter) fmtMsgTo(w io.Writer, color ansi.ANSI, msg string) {
	if !f.useColor {
		_, _ = fmt.Fprint(w, msg)
		return
	}
	_, _ = fmt.Fprint(w, color)
	_, _ = fmt.Fprint(w, msg)
	_, _ = fmt.Fprint(w, ansi.Reset)
}

func (f *formatter) fmtfMsgTo(w io.Writer, color ansi.ANSI, format string, args ...any) {
	if !f.useColor {
		_, _ = fmt.Fprintf(w, format, args...)
		return
	}
	_, _ = fmt.Fprint(w, color)
	_, _ = fmt.Fprintf(w, format, args...)
	_, _ = fmt.Fprint(w, ansi.Reset)
}

func (f *formatter) fmtTemplate(
	tmpl event.Template,
	prefix, msg, glyph string,
	txtCol, helpCol ansi.ANSI,
) []string {
	var buf strings.Builder

	if text, ok := template.Render(tmpl.TextField()); ok {
		f.fmtfMsgTo(&buf, txtCol, "[%s]%s %s%s", prefix, glyphR(glyph), f.redact(text), msg)
	}

	if snippet, ok := f.renderSnippet(tmpl.Span); ok {
		buf.WriteString("\n")
		buf.WriteString(f.redact(snippet))
	}

	if hint, ok := template.Render(tmpl.HintField()); ok {
		hint = strings.TrimSpace(f.redact(hint))
		if hint != "" {
			buf.WriteString("\n    ")
			f.fmtfMsgTo(&buf, helpCol, "%s hint:", glyphL(f.glyphs.hint))
			for l := range strings.SplitSeq(hint, "\n") {
				buf.WriteString("\n    ")
				f.fmtfMsgTo(&buf, helpCol, "     %s", l)
			}
		}
	}

	if help, ok := template.Render(tmpl.HelpField()); ok {
		help = strings.TrimSpace(f.redact(help))
		if help != "" {
			buf.WriteString("\n    ")
			f.fmtfMsgTo(&buf, helpCol, "%s help:", glyphL(f.glyphs.help))
			for l := range strings.SplitSeq(help, "\n") {
				buf.WriteString("\n    ")
				f.fmtfMsgTo(&buf, helpCol, "     %s", l)
			}
		}
	}

	return strings.Split(strings.TrimSpace(buf.String()), "\n")
}

func (f *formatter) renderSnippet(src *spec.Span) (string, bool) {
	if src == nil || f.store == nil || *src == (spec.Span{}) {
		return "", false
	}
	v := f.loadSnippet(src)
	if !v.ok {
		// No source text to show. Without a real position the pointer would
		// be "--> file:0:0" over "<source unavailable>" (pure noise: the
		// filename is already in the message), so drop the block entirely; a
		// real line:col still earns a header-only pointer.
		if v.line == 0 {
			return "", false
		}
		var b strings.Builder
		f.renderSnippetHeader(&b, v)
		return b.String(), true
	}
	var b strings.Builder
	f.renderSnippetHeader(&b, v)
	b.WriteString("\n")
	f.renderSnippetBody(&b, v)
	return b.String(), true
}

func (f *formatter) loadSnippet(src *spec.Span) snippet {
	text, ok := f.store.Line(src.Filename, src.StartLine)
	endCol := src.EndCol
	if src.StartLine < src.EndLine {
		// WARN: rune count, not len(). Span columns are 1-based rune
		// offsets, so a byte length overshoots the underline on any line
		// holding multi-byte runes.
		endCol = utf8.RuneCountInString(text) + 1
	}
	return snippet{
		filename: src.Filename,
		line:     src.StartLine,
		startCol: src.StartCol,
		endCol:   endCol,
		text:     text,
		ok:       ok,
	}
}

func (f *formatter) renderSnippetHeader(w io.Writer, v snippet) {
	_, _ = fmt.Fprintf(w, "  --> %s:%d:%d", v.filename, v.line, v.startCol)
}

// renderSnippetBody renders the numbered source line with its caret underline.
// Only called with a loaded line; renderSnippet handles the unavailable cases.
func (f *formatter) renderSnippetBody(w io.Writer, v snippet) {
	gutter := f.fmtfMsg(colSnippetGutter, "|")

	lineNo := strconv.Itoa(v.line)
	pad := strings.Repeat(" ", len(lineNo))

	_, _ = fmt.Fprintf(w, "  %s %s\n", pad, gutter)
	// WARN: through fmtMsg, not a raw %s of the color constant. Writing the
	// escape directly ignores useColor, so piped output and --color=never
	// both got literal escape bytes in the line-number gutter.
	_, _ = fmt.Fprintf(w, "  %s %s %s\n", f.fmtMsg(colSnippetGutter, lineNo), gutter, v.text)

	if v.startCol > 0 {
		_, _ = fmt.Fprintf(w, "  %s %s %s", pad, gutter, caretPadding(v.text, v.startCol))
		f.fmtMsgTo(w, colSnippetCaret, underlineRange(v.startCol, v.endCol))
	}
}

// caretPadding builds the run of whitespace that lines a caret up under
// column col of line.
//
// WARN: pads by display width, not one space per rune. A wide rune (CJK,
// emoji) occupies two cells, so one space per rune puts the caret short of
// its target by one cell for every wide rune before it.
func caretPadding(line string, col int) string {
	if col <= 1 {
		return ""
	}
	var b strings.Builder
	i := 1
	for _, r := range line {
		if i >= col {
			break
		}
		switch r {
		case '\t':
			b.WriteRune('\t')
		default:
			b.WriteString(strings.Repeat(" ", max(runewidth.RuneWidth(r), 1)))
		}
		i++
	}
	return b.String()
}

func underlineRange(start, end int) string {
	if end <= start {
		return "^"
	}
	return strings.Repeat("~", end-start)
}
