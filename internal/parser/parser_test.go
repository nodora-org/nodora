package parser

import "testing"

func TestParseValid(t *testing.T) {
	for _, src := range []string{
		"",
		"// only a comment\n",
		"const A = 1.25",
		`rule R { out x = input.match + input.in.out + input.signal.for }`,
		`rule R { out x = { if: 1, null: 2, rule: input.when } }`,
		`rule R { out x = [1, 2][0] }`,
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
		{"rule match {}", "1:6: syntax error: unexpected 'match', expecting identifier"},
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
