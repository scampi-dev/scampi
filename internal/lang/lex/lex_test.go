// SPDX-License-Identifier: GPL-3.0-only

package lex

import (
	"testing"

	"scampi.dev/scampi/internal/lang/token"
)

type want struct {
	kind token.Kind
	lit  string // raw text in source slice
}

// tokenize runs the lexer to EOF and returns all emitted tokens.
func tokenize(t *testing.T, src string) ([]token.Token, []Error) {
	t.Helper()
	l := New("test.scampi", []byte(src))
	var toks []token.Token
	for {
		tok := l.Next()
		toks = append(toks, tok)
		if tok.Kind == token.EOF {
			break
		}
		if len(toks) > 10000 {
			t.Fatal("lexer produced too many tokens (infinite loop?)")
		}
	}
	return toks, l.Errors()
}

// assertTokens checks that the emitted tokens (excluding EOF) match
// the expected sequence of kind+literal pairs.
func assertTokens(t *testing.T, src string, wants []want) {
	t.Helper()
	toks, errs := tokenize(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	// Strip trailing EOF for comparison.
	if toks[len(toks)-1].Kind == token.EOF {
		toks = toks[:len(toks)-1]
	}
	if len(toks) != len(wants) {
		t.Fatalf("got %d tokens, want %d\ngot:  %v\nwant: %v",
			len(toks), len(wants), toks, wants)
	}
	for i, w := range wants {
		got := toks[i]
		if got.Kind != w.kind {
			t.Errorf("token[%d]: got kind=%v, want %v", i, got.Kind, w.kind)
		}
		gotLit := src[got.Pos:got.End]
		if gotLit != w.lit {
			t.Errorf("token[%d]: got lit=%q, want %q", i, gotLit, w.lit)
		}
	}
}

// Idents and keywords
// -----------------------------------------------------------------------------

func Test_Lex_EmitsIdentTokens(t *testing.T) {
	assertTokens(t, "foo bar baz", []want{
		{token.Ident, "foo"},
		{token.Ident, "bar"},
		{token.Ident, "baz"},
		{token.Semi, ""},
	})
}

func Test_Lex_EmitsKeywordTokens(t *testing.T) {
	assertTokens(t, "import let func decl type enum for in if else return true false none self", []want{
		{token.Import, "import"},
		{token.Let, "let"},
		{token.Func, "func"},
		{token.Decl, "decl"},
		{token.Type, "type"},
		{token.Enum, "enum"},
		{token.For, "for"},
		{token.In, "in"},
		{token.If, "if"},
		{token.Else, "else"},
		{token.Return, "return"},
		{token.True, "true"},
		{token.False, "false"},
		{token.None, "none"},
		{token.Self, "self"},
		{token.Semi, ""},
	})
}

func Test_Lex_TreatsUnderscoresAndDigitsAsIdents(t *testing.T) {
	assertTokens(t, "_foo bar_1 x2y", []want{
		{token.Ident, "_foo"},
		{token.Ident, "bar_1"},
		{token.Ident, "x2y"},
		{token.Semi, ""},
	})
}

// Integers
// -----------------------------------------------------------------------------

func Test_Lex_EmitsIntTokens(t *testing.T) {
	assertTokens(t, "0 42 100 0xFF 0b1010 0o755", []want{
		{token.Int, "0"},
		{token.Int, "42"},
		{token.Int, "100"},
		{token.Int, "0xFF"},
		{token.Int, "0b1010"},
		{token.Int, "0o755"},
		{token.Semi, ""},
	})
}

func Test_Lex_ErrorsOnInvalidNumber(t *testing.T) {
	_, errs := tokenize(t, "123abc")
	if len(errs) == 0 {
		t.Fatal("expected error for 123abc")
	}
	if errs[0].Kind != ErrInvalidNumber {
		t.Errorf("got error kind %v, want ErrInvalidNumber", errs[0].Kind)
	}
}

func Test_Lex_ErrorsOnBareHexPrefix(t *testing.T) {
	_, errs := tokenize(t, "0x")
	if len(errs) == 0 {
		t.Fatal("expected error for 0x")
	}
	if errs[0].Kind != ErrInvalidNumber {
		t.Errorf("got error kind %v, want ErrInvalidNumber", errs[0].Kind)
	}
}

// Operators and delimiters
// -----------------------------------------------------------------------------

func Test_Lex_EmitsOperatorTokens(t *testing.T) {
	assertTokens(t, "+ - * / % == != < > <= >= && || ! = : .", []want{
		{token.Plus, "+"},
		{token.Minus, "-"},
		{token.Star, "*"},
		{token.Slash, "/"},
		{token.Percent, "%"},
		{token.Eq, "=="},
		{token.Neq, "!="},
		{token.Lt, "<"},
		{token.Gt, ">"},
		{token.Leq, "<="},
		{token.Geq, ">="},
		{token.And, "&&"},
		{token.Or, "||"},
		{token.Not, "!"},
		{token.Assign, "="},
		{token.Colon, ":"},
		{token.Dot, "."},
	})
}

func Test_Lex_EmitsDelimiterTokens(t *testing.T) {
	assertTokens(t, "{ } [ ] ( ) ,", []want{
		{token.LBrace, "{"},
		{token.RBrace, "}"},
		{token.LBrack, "["},
		{token.RBrack, "]"},
		{token.LParen, "("},
		{token.RParen, ")"},
		{token.Comma, ","},
	})
}

// Strings
// -----------------------------------------------------------------------------

func Test_Lex_EmitsStringToken(t *testing.T) {
	assertTokens(t, `"hello"`, []want{
		{token.String, "hello"},
		{token.Semi, ""},
	})
}

func Test_Lex_StringWithEscapes(t *testing.T) {
	assertTokens(t, `"a\nb\tc\\d\"e"`, []want{
		{token.String, `a\nb\tc\\d\"e`},
		{token.Semi, ""},
	})
}

func Test_Lex_EmitsEmptyStringToken(t *testing.T) {
	assertTokens(t, `""`, []want{
		{token.String, ""},
		{token.Semi, ""},
	})
}

func Test_Lex_ErrorsOnUnterminatedString(t *testing.T) {
	_, errs := tokenize(t, `"no end`)
	if len(errs) == 0 {
		t.Fatal("expected error for unterminated string")
	}
	if errs[0].Kind != ErrUnterminatedString {
		t.Errorf("got error kind %v, want ErrUnterminatedString", errs[0].Kind)
	}
}

func Test_Lex_AnchorsUnterminatedStringAtOpeningQuote(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want uint32
	}{
		{`"`, 0},
		{`x = "a${b}c`, 4},
		{"x = \"a${b}c\nlet y = 1", 4},
	} {
		_, errs := tokenize(t, tc.src)
		if len(errs) == 0 || errs[0].Span.Start != tc.want {
			t.Errorf("%q: errs = %v, want first span to start at %d", tc.src, errs, tc.want)
		}
	}
}

func Test_Lex_ErrorsOnInvalidEscape(t *testing.T) {
	_, errs := tokenize(t, `"bad\xescape"`)
	if len(errs) == 0 {
		t.Fatal("expected error for invalid escape")
	}
	if errs[0].Kind != ErrInvalidEscape {
		t.Errorf("got error kind %v, want ErrInvalidEscape", errs[0].Kind)
	}
}

// Multi-line (backtick) strings
// -----------------------------------------------------------------------------

func Test_MultiLineString_EmitsEmptyToken(t *testing.T) {
	assertTokens(t, "``", []want{
		{token.StringMulti, ""},
		{token.Semi, ""},
	})
}

func Test_MultiLineString_EmitsSingleTokenInline(t *testing.T) {
	assertTokens(t, "`hello`", []want{
		{token.StringMulti, "hello"},
		{token.Semi, ""},
	})
}

func Test_MultiLineString_PreservesLiteralNewlines(t *testing.T) {
	src := "`line one\nline two\n`"
	assertTokens(t, src, []want{
		{token.StringMulti, "line one\nline two\n"},
		{token.Semi, ""},
	})
}

func Test_MultiLineString_TreatsDoubleQuoteAsLiteral(t *testing.T) {
	// Interior `"` is just a literal - no quoting needed in backtick.
	src := "`he said \"hi\"`"
	assertTokens(t, src, []want{
		{token.StringMulti, `he said "hi"`},
		{token.Semi, ""},
	})
}

func Test_MultiLineString_EmitsInterpolationTokens(t *testing.T) {
	src := "`hello ${name}!`"
	assertTokens(t, src, []want{
		{token.StringMultiBeg, "hello "},
		{token.LInterp, "${"},
		{token.Ident, "name"},
		{token.RInterp, "}"},
		{token.StringMultiEnd, "!"},
		{token.Semi, ""},
	})
}

func Test_MultiLineString_KeepsMultiModeAfterInterp(t *testing.T) {
	// Verify that the multi flag is restored after RInterp closes the
	// interp frame - the second segment still allows newlines.
	src := "`a${x}\nb`"
	assertTokens(t, src, []want{
		{token.StringMultiBeg, "a"},
		{token.LInterp, "${"},
		{token.Ident, "x"},
		{token.RInterp, "}"},
		{token.StringMultiEnd, "\nb"},
		{token.Semi, ""},
	})
}

func Test_MultiLineString_PreservesEscapedBacktickAndDollar(t *testing.T) {
	src := "`literal \\` and \\${ stay literal`"
	assertTokens(t, src, []want{
		{token.StringMulti, `literal \` + "`" + ` and \${ stay literal`},
		{token.Semi, ""},
	})
}

func Test_MultiLineString_ErrorsOnUnterminated(t *testing.T) {
	_, errs := tokenize(t, "`no end")
	if len(errs) == 0 {
		t.Fatal("expected error for unterminated multi-line string")
	}
	if errs[0].Kind != ErrUnterminatedString {
		t.Errorf("got error kind %v, want ErrUnterminatedString", errs[0].Kind)
	}
}

// String interpolation
// -----------------------------------------------------------------------------

func Test_Lex_EmitsInterpolationTokens(t *testing.T) {
	assertTokens(t, `"hello ${name} world"`, []want{
		{token.StringBeg, "hello "},
		{token.LInterp, "${"},
		{token.Ident, "name"},
		{token.RInterp, "}"},
		{token.StringEnd, " world"},
		{token.Semi, ""},
	})
}

func Test_Lex_EmitsStringContBetweenInterpolations(t *testing.T) {
	assertTokens(t, `"${a} and ${b}"`, []want{
		{token.StringBeg, ""},
		{token.LInterp, "${"},
		{token.Ident, "a"},
		{token.RInterp, "}"},
		{token.StringCont, " and "},
		{token.LInterp, "${"},
		{token.Ident, "b"},
		{token.RInterp, "}"},
		{token.StringEnd, ""},
		{token.Semi, ""},
	})
}

func Test_Lex_EmitsExprTokensInsideInterpolation(t *testing.T) {
	assertTokens(t, `"${x + y}"`, []want{
		{token.StringBeg, ""},
		{token.LInterp, "${"},
		{token.Ident, "x"},
		{token.Plus, "+"},
		{token.Ident, "y"},
		{token.RInterp, "}"},
		{token.StringEnd, ""},
		{token.Semi, ""},
	})
}

func Test_Lex_TracksBraceDepthInsideInterpolation(t *testing.T) {
	// Ensures inner { } inside ${...} are not confused with interp close.
	assertTokens(t, `"${ {k: v} }"`, []want{
		{token.StringBeg, ""},
		{token.LInterp, "${"},
		{token.LBrace, "{"},
		{token.Ident, "k"},
		{token.Colon, ":"},
		{token.Ident, "v"},
		{token.RBrace, "}"},
		{token.RInterp, "}"},
		{token.StringEnd, ""},
		{token.Semi, ""},
	})
}

// Comments
// -----------------------------------------------------------------------------

func Test_Lex_SkipsLineComment(t *testing.T) {
	assertTokens(t, "foo // this is a comment\nbar", []want{
		{token.Ident, "foo"},
		{token.Semi, "\n"},
		{token.Ident, "bar"},
		{token.Semi, ""},
	})
}

func Test_Lex_SkipsLineCommentAtEOF(t *testing.T) {
	assertTokens(t, "foo // trailing comment no newline", []want{
		{token.Ident, "foo"},
		{token.Semi, ""},
	})
}

func Test_Lex_SkipsInlineBlockComment(t *testing.T) {
	assertTokens(t, "foo /* inline */ bar", []want{
		{token.Ident, "foo"},
		{token.Ident, "bar"},
		{token.Semi, ""},
	})
}

func Test_Lex_EmitsSemiForMultilineBlockComment(t *testing.T) {
	assertTokens(t, "foo /* line one\nline two */ bar", []want{
		{token.Ident, "foo"},
		{token.Semi, ""},
		{token.Ident, "bar"},
		{token.Semi, ""},
	})
}

func Test_Lex_SkipsNestedBlockComment(t *testing.T) {
	assertTokens(t, "foo /* outer /* inner */ still outer */ bar", []want{
		{token.Ident, "foo"},
		{token.Ident, "bar"},
		{token.Semi, ""},
	})
}

func Test_Lex_SkipsDeeplyNestedBlockComment(t *testing.T) {
	assertTokens(t, "foo /* a /* b /* c */ b */ a */ bar", []want{
		{token.Ident, "foo"},
		{token.Ident, "bar"},
		{token.Semi, ""},
	})
}

func Test_Lex_ErrorsOnUnterminatedBlockComment(t *testing.T) {
	_, errs := tokenize(t, "foo /* never closed")
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
	if errs[0].Kind != ErrUnterminatedComment {
		t.Errorf("got error kind %v, want ErrUnterminatedComment", errs[0].Kind)
	}
}

func Test_Lex_ErrorsOnUnterminatedNestedBlockComment(t *testing.T) {
	_, errs := tokenize(t, "foo /* outer /* inner */ ")
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
	if errs[0].Kind != ErrUnterminatedComment {
		t.Errorf("got error kind %v, want ErrUnterminatedComment", errs[0].Kind)
	}
}

func Test_Lex_SlashIsDivisionNotComment(t *testing.T) {
	assertTokens(t, "a / b", []want{
		{token.Ident, "a"},
		{token.Slash, "/"},
		{token.Ident, "b"},
		{token.Semi, ""},
	})
}

func Test_Lex_EmitsAtToken(t *testing.T) {
	assertTokens(t, "@nonempty", []want{
		{token.At, "@"},
		{token.Ident, "nonempty"},
		{token.Semi, ""},
	})
}

func Test_Lex_EmitsAtTokenWithCallArgs(t *testing.T) {
	assertTokens(t, "@since(version=\"0.5\")", []want{
		{token.At, "@"},
		{token.Ident, "since"},
		{token.LParen, "("},
		{token.Ident, "version"},
		{token.Assign, "="},
		{token.String, "0.5"},
		{token.RParen, ")"},
		{token.Semi, ""},
	})
}

// Whitespace and ASI
// -----------------------------------------------------------------------------

func Test_ASI_EmitsSemiAfterIdent(t *testing.T) {
	assertTokens(t, "foo\nbar", []want{
		{token.Ident, "foo"},
		{token.Semi, "\n"},
		{token.Ident, "bar"},
		{token.Semi, ""},
	})
}

func Test_ASI_EmitsSemiAfterLiteral(t *testing.T) {
	assertTokens(t, "42\n\"x\"", []want{
		{token.Int, "42"},
		{token.Semi, "\n"},
		{token.String, "x"},
		{token.Semi, ""},
	})
}

func Test_ASI_SkipsSemiAfterOperator(t *testing.T) {
	assertTokens(t, "1 +\n2", []want{
		{token.Int, "1"},
		{token.Plus, "+"},
		{token.Int, "2"},
		{token.Semi, ""},
	})
}

func Test_ASI_SkipsSemiAfterComma(t *testing.T) {
	assertTokens(t, "a,\nb", []want{
		{token.Ident, "a"},
		{token.Comma, ","},
		{token.Ident, "b"},
		{token.Semi, ""},
	})
}

func Test_ASI_SkipsSemiAfterOpenBrace(t *testing.T) {
	assertTokens(t, "foo {\nbar = 1\n}", []want{
		{token.Ident, "foo"},
		{token.LBrace, "{"},
		{token.Ident, "bar"},
		{token.Assign, "="},
		{token.Int, "1"},
		{token.Semi, "\n"},
		{token.RBrace, "}"},
		{token.Semi, ""},
	})
}

func Test_Lex_CollapsesBlankLinesIntoOneSemi(t *testing.T) {
	// Multiple blank lines should collapse into one Semi.
	assertTokens(t, "a\n\n\nb", []want{
		{token.Ident, "a"},
		{token.Semi, "\n"},
		{token.Ident, "b"},
		{token.Semi, ""},
	})
}

// Realistic snippet
// -----------------------------------------------------------------------------

func Test_Lex_SucceedsOnRealSnippet(t *testing.T) {
	src := `import "std"

let x = 42
std.pkg { packages = ["nginx"], state = present }
`
	toks, errs := tokenize(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	// Just check that we produced sensible tokens and ended at EOF.
	last := toks[len(toks)-1]
	if last.Kind != token.EOF {
		t.Errorf("last token should be EOF, got %v", last.Kind)
	}
	// Sanity check: first meaningful token is 'import'.
	if toks[0].Kind != token.Import {
		t.Errorf("first token: got %v, want Import", toks[0].Kind)
	}
}
