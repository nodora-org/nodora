package parser

import (
	"testing"

	"nodora.org/nodora/internal/ast"
)

func TestParseValid(t *testing.T) {
	for _, src := range []string{
		"",
		"// only a comment\n",
		"const A = 1.25",
		`rule R { out x = input.match + input.in.out + input.signal.for }`,
		`rule R { out x = { if: 1, null: 2, rule: input.when } }`,
		`rule R { out x = [1, 2][0] }`,
		`rule R { out x = "C:\\dir\n\t\r\"" }`,
		// trailing commas
		"signal S(a, b,)\nrule R { emit S(1, 2,) when true }",
		"rule R {\n  out x = max(\n    1,\n    2,\n  )\n}",
		`rule R { out x = arrays::map([1, 2,], |v| v,) }`,
		`rule R { out x = [1,] }`,
		// pattern alternatives next to lambdas, which also use '|'
		`rule R { out x = arrays::map(input.xs, |v| match v { "a" | "b" => |w| w, in [1] | 2 => |w| w, _ => |w| w }) }`,
		// a match without a scrutinee next to one whose scrutinee is an object
		`rule R { out x = match { a => 1, "s" == b => 2, {c: 1}.c == 1 => 3, _ => 4, } }`,
		`rule R { out x = match { a: 1, "b": 2 } { _ => 1 } }`,
		`rule R { out x = match {} { _ => 1 } }`,
	} {
		if _, err := Parse(src); err != nil {
			t.Errorf("Parse(%q): %v", src, err)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		src  string
		want string
	}{
		{"rule R {\n  out x = \n}", "3:1: syntax error: unexpected '}'"},
		{"rule R { a + 1 }", "1:12: syntax error: unexpected '+', expecting '='"},
		{"rule R { out x = 5. }", "1:21: syntax error: unexpected '}'"},
		{"rule R { out x = 1.2.3 }", "1:22: syntax error: unexpected number"},
		{"rule R { out x = \"abc }", "1:18: unterminated string"},
		{"rule R { out x = 1 @ 2 }", "1:20: unexpected character: @"},
		{`rule R { out x = "C:\dir" }`, `1:21: invalid escape sequence '\d' (use '\\' for a backslash)`},
		{`rule R {
 out x = "ok\n\t\"\\" + "\é" }`, `2:26: invalid escape sequence '\é' (use '\\' for a backslash)`},
		{"rule match {}", "1:6: syntax error: unexpected 'match', expecting identifier"},
		{"rule R {\n  out x = 1 +\n", "3:1: syntax error: unexpected end of input"},
		{"rule R { out x =", "1:17: syntax error: unexpected end of input"},
		{"rule R { out x = 1 // done", "1:27: syntax error: unexpected end of input, expecting identifier or 'emit' or 'out' or '}'"},
	}
	for _, tt := range tests {
		_, err := Parse(tt.src)
		if err == nil {
			t.Errorf("Parse(%q): expected an error", tt.src)
			continue
		}
		if err.Error() != tt.want {
			t.Errorf("Parse(%q):\n got: %s\nwant: %s", tt.src, err.Error(), tt.want)
		}
	}
}

func TestTrailingCommas(t *testing.T) {
	prog, err := Parse("signal S(a, b,)\nrule R { emit S(1, 2,) out x = f(1,) out y = [1, 2,] }")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(prog.Decls[0].(*ast.Signal).Params); n != 2 {
		t.Errorf("signal params: got %d, want 2", n)
	}
	stmts := prog.Decls[1].(*ast.Rule).Statements
	if n := len(stmts[0].(*ast.EmitStatement).Args); n != 2 {
		t.Errorf("emit args: got %d, want 2", n)
	}
	if n := len(stmts[1].(*ast.Assignment).Expr.(*ast.CallExpr).Args); n != 1 {
		t.Errorf("call args: got %d, want 1", n)
	}
	if n := len(stmts[2].(*ast.Assignment).Expr.(*ast.ArrayLiteral).Elements); n != 2 {
		t.Errorf("array elements: got %d, want 2", n)
	}

	for _, src := range []string{
		"rule R { out x = f(,) }",
		"rule R { out x = f(1,,) }",
		"rule R { out x = [,] }",
		"signal S(,)",
		"rule R { out x = arrays::map([1], |v,| v) }",
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("Parse(%q): expected an error", src)
		}
	}
}

func TestRangePatternErrors(t *testing.T) {
	// these are the forms that must not parse
	for _, src := range []string{
		"rule R { out x = match input.x { .. => 1, _ => 2 } }",
		"rule R { out x = match input.x { ..= => 1, _ => 2 } }",
		"rule R { out x = match input.x { 1...2 => 1, _ => 2 } }",
		"rule R { out x = match input.x { 1..2..3 => 1, _ => 2 } }",
		"rule R { out x = 1..2 }",
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("Parse(%q): expected an error", src)
		}
	}
}

func TestNumberLiterals(t *testing.T) {
	for _, lit := range []string{
		"0", "42", "1.25", "1_000_000", "1_000.000_1",
		"1e6", "1E6", "2.5e-3", "1e+10", "1_0e1_0",
	} {
		prog, err := Parse("const A = " + lit)
		if err != nil {
			t.Errorf("%s: %v", lit, err)
			continue
		}
		if got := prog.Decls[0].(*ast.Const).Value.(*ast.NumberLiteral).Raw; got != lit {
			t.Errorf("%s: lexed as %q", lit, got)
		}
	}
}

func TestNumberLiteralErrors(t *testing.T) {
	const prefix = "const A = "
	tests := []struct {
		lit  string
		want string
	}{
		{"1_", "1:12: invalid number: '_' must be between digits"},
		{"1__0", "1:12: invalid number: '_' must be between digits"},
		{"1_.5", "1:12: invalid number: '_' must be between digits"},
		{"1.5_", "1:14: invalid number: '_' must be between digits"},
		{"1e", "1:12: invalid number: exponent has no digits"},
		{"1e+", "1:12: invalid number: exponent has no digits"},
		{"1e_5", "1:12: invalid number: exponent has no digits"},
		{"1e5_", "1:14: invalid number: '_' must be between digits"},
	}
	for _, tt := range tests {
		_, err := Parse(prefix + tt.lit)
		if err == nil {
			t.Errorf("%s: expected an error", tt.lit)
			continue
		}
		if err.Error() != tt.want {
			t.Errorf("%s:\n got: %s\nwant: %s", tt.lit, err.Error(), tt.want)
		}
	}
}

func TestStringEscapes(t *testing.T) {
	tests := []struct {
		lit  string
		want string
	}{
		{`plain`, "plain"},
		{`a\nb\tc\rd`, "a\nb\tc\rd"},
		{`q\"q`, `q"q`},
		{`C:\\dir`, `C:\dir`},
		{`caf\u00e9`, "café"},
		{`caf\u00E9!`, "café!"},
		{`\u{1F600}`, "😀"},
		{`\u{41}\u{10FFFF}`, "A\U0010FFFF"},
		{`multi
line`, "multi\nline"},
		{`ünïcödé`, "ünïcödé"},
	}
	for _, tt := range tests {
		prog, err := Parse(`const A = "` + tt.lit + `"`)
		if err != nil {
			t.Errorf("%q: %v", tt.lit, err)
			continue
		}
		got := prog.Decls[0].(*ast.Const).Value.(*ast.StringLiteral).Value
		if got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.lit, got, tt.want)
		}
	}
}

func TestStringEscapeErrors(t *testing.T) {
	const prefix = `const A = "`
	tests := []struct {
		lit  string
		want string
	}{
		{`\d`, `1:12: invalid escape sequence '\d' (use '\\' for a backslash)`},
		{`\u12`, `1:12: invalid unicode escape: '\u' must be followed by 4 hex digits, or use '\u{...}'`},
		{`\u12zz`, `1:12: invalid unicode escape: '\u' must be followed by 4 hex digits, or use '\u{...}'`},
		{`\u{}`, `1:12: invalid unicode escape: '\u{' must be followed by 1 to 6 hex digits and '}'`},
		{`\u{1234567}`, `1:12: invalid unicode escape: '\u{' must be followed by 1 to 6 hex digits and '}'`},
		{`\u{12`, `1:12: invalid unicode escape: '\u{' must be followed by 1 to 6 hex digits and '}'`},
		{`\u{110000}`, `1:12: invalid unicode escape: U+110000 is out of range`},
		{`\uD83D\uDE00`, `1:12: invalid unicode escape: U+D83D is a surrogate, use '\u{...}' with the full code point`},
		{`\u{DFFF}`, `1:12: invalid unicode escape: U+DFFF is a surrogate, use '\u{...}' with the full code point`},
		{`\`, `1:11: unterminated string`},
		// a non-printable character after the backslash is named, not printed
		{"\\\n", `1:12: invalid escape sequence: '\' followed by U+000A (use '\\' for a backslash)`},
		{"\\\t", `1:12: invalid escape sequence: '\' followed by U+0009 (use '\\' for a backslash)`},
	}
	for _, tt := range tests {
		_, err := Parse(prefix + tt.lit + `"`)
		if err == nil {
			t.Errorf("%q: expected an error", tt.lit)
			continue
		}
		if err.Error() != tt.want {
			t.Errorf("%q:\n got: %s\nwant: %s", tt.lit, err.Error(), tt.want)
		}
	}
}

func TestKeywordsAsFieldNames(t *testing.T) {
	for kw := range keywords {
		for _, src := range []string{
			"rule R { out x = input." + kw + " }",
			"rule R { out x = { " + kw + ": 1 } }",
		} {
			if _, err := Parse(src); err != nil {
				t.Errorf("keyword %q: Parse(%q): %v", kw, src, err)
			}
		}
	}
}
