package tester

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "nodora.org/nodora/pkg/registry/all"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSuite(t *testing.T, ruleset, cases string) Suite {
	t.Helper()
	dir := t.TempDir()
	s := Suite{
		RulesetPath: filepath.Join(dir, "Sample"+RulesetExt),
		TestPath:    filepath.Join(dir, "Sample"+TestExt),
	}
	writeFile(t, s.RulesetPath, ruleset)
	writeFile(t, s.TestPath, cases)
	return s
}

func assertCases(t *testing.T, s Suite, opts Options, want map[string]string) {
	t.Helper()
	res := Run(s, opts)
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if len(res.Cases) != len(want) {
		t.Fatalf("ran %d cases, want %d", len(res.Cases), len(want))
	}
	for _, c := range res.Cases {
		substr, ok := want[c.Name]
		if !ok {
			t.Errorf("unexpected case %q", c.Name)
			continue
		}
		failures := strings.Join(c.Failures, "\n")
		switch {
		case substr == "" && !c.Passed():
			t.Errorf("%s: want pass, got %v", c.Name, c.Failures)
		case substr != "" && !strings.Contains(failures, substr):
			t.Errorf("%s: want failure containing %q, got %v", c.Name, substr, c.Failures)
		}
	}
}

func TestDiscover(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{
		"A.ruleset", "A.test.json",
		"nested/B.ruleset", "nested/B.test.json",
		"NoTests.ruleset",
		".hidden/C.ruleset", ".hidden/C.test.json",
	} {
		writeFile(t, filepath.Join(dir, name), "")
	}

	t.Chdir(dir)

	// the same suite reached through the directory, a relative path, an
	// absolute path and its test file is only returned once
	suites, err := Discover([]string{".", "A.ruleset", filepath.Join(dir, "A.ruleset"), "A.test.json"})
	if err != nil {
		t.Fatal(err)
	}
	if len(suites) != 2 {
		t.Fatalf("want 2 suites, got %d: %+v", len(suites), suites)
	}
	if filepath.Base(suites[0].RulesetPath) != "A.ruleset" || filepath.Base(suites[1].TestPath) != "B.test.json" {
		t.Errorf("unexpected suites: %+v", suites)
	}

	if _, err := Discover([]string{"NoTests.ruleset"}); err == nil {
		t.Error("want an error for an explicit ruleset without tests")
	}
}

func TestRunSuiteErrors(t *testing.T) {
	cases := []struct {
		name, ruleset, tests, want string
	}{
		{"compile error", "rule R { out x = }", "[]", "syntax error"},
		{"unknown field", "rule R { out x = input.x }", `[{ "expected": { "output": { "x": 1 } } }]`, `unknown field "output"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Run(writeSuite(t, tc.ruleset, tc.tests), Options{})
			if res.Error == nil || !strings.Contains(res.Error.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, res.Error)
			}
		})
	}
}

func TestRunOutputs(t *testing.T) {
	s := writeSuite(t, "rule R {\n  out x = input.x\n  out y = input.y\n}", `[
	  { "name": "match", "input": { "x": 1, "y": 2 }, "expected": { "outputs": { "x": 1, "y": 2 } } },
	  { "name": "partial", "input": { "x": 1, "y": 2 }, "expected": { "outputs": { "x": 1 } } },
	  { "name": "wrong value", "input": { "x": 1 }, "expected": { "outputs": { "x": 2 } } },
	  { "name": "undefined", "input": { "x": 1 }, "expected": { "outputs": { "y": 1 } } }
	]`)
	assertCases(t, s, Options{}, map[string]string{
		"match":       "",
		"partial":     "",
		"wrong value": `output "x"`,
		"undefined":   "<undefined>",
	})
}

func TestRunSignals(t *testing.T) {
	s := writeSuite(t, "signal S(n)\nrule R {\n  emit S(1)\n  emit S(2)\n  emit S(3)\n}", `[
	  { "name": "all", "expected": { "emitted_signals": [
	    { "name": "S", "args": [1] }, { "name": "S", "args": [2] }, { "name": "S", "args": [3] }] } },
	  { "name": "subsequence", "expected": { "emitted_signals": [{ "name": "S", "args": [1] }, { "name": "S", "args": [3] }] } },
	  { "name": "wrong order", "expected": { "emitted_signals": [{ "name": "S", "args": [3] }, { "name": "S", "args": [1] }] } },
	  { "name": "repeated", "expected": { "emitted_signals": [{ "name": "S", "args": [1] }, { "name": "S", "args": [1] }] } },
	  { "name": "wrong args", "expected": { "emitted_signals": [{ "name": "S", "args": [4] }] } },
	  { "name": "none listed", "strict": true, "expected": {} }
	]`)

	t.Run("default", func(t *testing.T) {
		assertCases(t, s, Options{}, map[string]string{
			"all":         "",
			"subsequence": "",
			"wrong order": "to be emitted",
			"repeated":    "to be emitted",
			"wrong args":  "to be emitted",
			"none listed": "emitted_signals",
		})
	})
	t.Run("strict", func(t *testing.T) {
		assertCases(t, s, Options{Strict: true}, map[string]string{
			"all":         "",
			"subsequence": "emitted_signals",
			"wrong order": "emitted_signals",
			"repeated":    "emitted_signals",
			"wrong args":  "emitted_signals",
			"none listed": "emitted_signals",
		})
	})
}

func TestRunStrict(t *testing.T) {
	s := writeSuite(t, "rule R {\n  out x = input.x\n  out y = input.y\n}", `[
	  { "name": "extra output", "input": { "x": 1, "y": 2 }, "expected": { "outputs": { "x": 1 } } },
	  { "name": "case strict", "strict": true, "input": { "x": 1, "y": 2 }, "expected": { "outputs": { "x": 1 } } },
	  { "name": "case strict false", "strict": false, "input": { "x": 1, "y": 2 }, "expected": { "outputs": { "x": 1 } } },
	  { "name": "no outputs", "strict": true, "input": {}, "expected": { "outputs": {} } },
	  { "name": "unexpected output", "strict": true, "input": { "x": 1 }, "expected": { "outputs": {} } }
	]`)

	t.Run("default", func(t *testing.T) {
		assertCases(t, s, Options{}, map[string]string{
			"extra output":      "",
			"case strict":       `unexpected output "y"`,
			"case strict false": "",
			"no outputs":        "",
			"unexpected output": `unexpected output "x"`,
		})
	})
	t.Run("--strict", func(t *testing.T) {
		assertCases(t, s, Options{Strict: true}, map[string]string{
			"extra output":      `unexpected output "y"`,
			"case strict":       `unexpected output "y"`,
			"case strict false": `unexpected output "y"`,
			"no outputs":        "",
			"unexpected output": `unexpected output "x"`,
		})
	})
}

func TestRunErr(t *testing.T) {
	s := writeSuite(t, "rule R { out x = int(input.x) }", `[
	  { "name": "any error", "input": { "x": "abc" }, "err": true },
	  { "name": "substring", "input": { "x": "abc" }, "err": "cannot parse" },
	  { "name": "wrong substring", "input": { "x": "abc" }, "err": "something else" },
	  { "name": "no error", "input": { "x": "1" }, "err": true },
	  { "name": "unexpected error", "input": { "x": "abc" }, "expected": { "outputs": { "x": 1 } } },
	  { "name": "invalid err", "input": { "x": "1" }, "err": 3 }
	]`)
	assertCases(t, s, Options{}, map[string]string{
		"any error":        "",
		"substring":        "",
		"wrong substring":  "error mismatch",
		"no error":         "expected an evaluation error",
		"unexpected error": "unexpected diagnostic",
		"invalid err":      `"err" must be`,
	})
}

func TestRunDiagnostics(t *testing.T) {
	s := writeSuite(t, "rule R {\n  out x = int(input.x)\n  out y = input.y * 2\n  out z = input.z / input.w\n}", `[
	  { "name": "outputs next to an error", "input": { "x": "abc", "y": 2 }, "err": "cannot parse", "expected": { "outputs": { "y": 4 } } },
	  { "name": "listed error", "input": { "x": "abc" }, "expected": { "diagnostics": [{ "level": "error", "origin": "int", "message": "cannot parse" }] } },
	  { "name": "missing diagnostic", "input": { "x": "1" }, "expected": { "diagnostics": [{ "message": "cannot parse" }] } },
	  { "name": "warning", "input": { "z": 1, "w": 0 }, "expected": { "diagnostics": [{ "level": "warning", "origin": "div" }] } },
	  { "name": "wrong level", "input": { "z": 1, "w": 0 }, "expected": { "diagnostics": [{ "level": "error", "origin": "div" }] } },
	  { "name": "warnings do not fail", "input": { "y": "a", "z": 1, "w": 0 }, "expected": { "outputs": {} }, "strict": true },
	  { "name": "note", "input": { "y": "a" }, "expected": { "diagnostics": [{ "level": "note", "message": "operator '*' cannot be applied" }] } },
	  { "name": "nothing dropped", "input": { "y": "a" }, "expected": { "dropped_diagnostics": 1 } }
	]`)
	assertCases(t, s, Options{}, map[string]string{
		"outputs next to an error": "",
		"listed error":             "",
		"missing diagnostic":       "diagnostic not reported",
		"warning":                  "",
		"wrong level":              "diagnostic not reported",
		"warnings do not fail":     "",
		"note":                     "",
		"nothing dropped":          "dropped diagnostics: expected 1, got 0",
	})

	invalid := writeSuite(t, "rule R { out x = 1 }", `[{ "expected": { "diagnostics": [{ "level": "loud" }] } }]`)
	if res := Run(invalid, Options{}); res.Error == nil || !strings.Contains(res.Error.Error(), "unknown diagnostic level") {
		t.Errorf("an invalid level: got %v, want an unknown level error", res.Error)
	}
}

func TestRunRuleSelection(t *testing.T) {
	s := writeSuite(t, "rule A { out v = 1 }\nrule B { out v = 2 }", `[
	  { "name": "named", "rule": "B", "expected": { "outputs": { "v": 2 } } },
	  { "name": "ambiguous", "expected": { "outputs": { "v": 1 } } },
	  { "name": "unknown", "rule": "Nope", "err": true }
	]`)
	assertCases(t, s, Options{}, map[string]string{
		"named":     "",
		"ambiguous": `set "rule"`,
		"unknown":   `unknown rule "Nope"`,
	})
}

func TestRunNoExpectations(t *testing.T) {
	s := writeSuite(t, "rule R { out x = input.x }", `[
	  { "name": "no expected", "input": { "x": 1 } },
	  { "name": "empty expected", "input": { "x": 1 }, "expected": { "outputs": {}, "emitted_signals": [] } }
	]`)
	assertCases(t, s, Options{}, map[string]string{
		"no expected":    "no expectations",
		"empty expected": "no expectations",
	})
}

func TestRunFilter(t *testing.T) {
	s := writeSuite(t, "rule R { out x = 1 }", `[
	  { "name": "first", "expected": { "outputs": { "x": 1 } } },
	  { "name": "second", "expected": { "outputs": { "x": 1 } } },
	  { "expected": { "outputs": { "x": 1 } } }
	]`)

	cases := map[string]int{"^first$": 1, "^(first|second)$": 2, `^case #3$`: 1, "nomatch": 0}
	for pattern, want := range cases {
		res := Run(s, Options{Filter: regexp.MustCompile(pattern)})
		if len(res.Cases) != want || res.Skipped != 3-want {
			t.Errorf("%s: ran %d, skipped %d; want %d ran", pattern, len(res.Cases), res.Skipped, want)
		}
	}
}

func TestEqual(t *testing.T) {
	cases := []struct {
		a, b any
		want bool
	}{
		{0.1 + 0.2, 0.3, true},
		{1.0, 1.0001, false},
		{[]any{1.0, "x"}, []any{1.0, "x"}, true},
		{map[string]any{"a": 1.0}, map[string]any{"a": 1.0, "b": 2.0}, false},
		{nil, nil, true},
		{"1", 1.0, false},
	}
	for i, c := range cases {
		if got := equal(c.a, c.b); got != c.want {
			t.Errorf("case %d: equal(%v, %v) = %v", i, c.a, c.b, got)
		}
	}
}

func TestRunSchema(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "shared.schema"), "Item { price: number }")
	writeFile(t, filepath.Join(dir, "Sample.ruleset"), "rule R for Order { out total = input.item.price }")
	writeFile(t, filepath.Join(dir, "Sample.test.json"), `[
	  { "name": "typed", "input": { "item": { "price": 3 } }, "expected": { "outputs": { "total": 3 } } }
	]`)

	suites, err := Discover([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	s := suites[0]

	// without the sibling schema, the rule's schema is missing
	res := Run(s, Options{})
	if res.Error == nil || !strings.Contains(res.Error.Error(), "no schema was provided") {
		t.Fatalf("without schemas: want a compile error, got %v", res.Error)
	}

	// the sibling schema is found by Discover and can use types from shared files
	writeFile(t, filepath.Join(dir, "Sample.schema"), "Order { item: Item }")
	suites, err = Discover([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	s = suites[0]
	if filepath.Base(s.SchemaPath) != "Sample.schema" {
		t.Fatalf("sibling schema not discovered: %+v", s)
	}
	shared := filepath.Join(dir, "shared.schema")
	assertCases(t, s, Options{SchemaFiles: []string{shared}}, map[string]string{"typed": ""})

	// passing the sibling explicitly as well does not declare its types twice
	assertCases(t, s, Options{SchemaFiles: []string{shared, s.SchemaPath}}, map[string]string{"typed": ""})
}
