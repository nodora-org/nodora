package tester

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"nodora.org/nodora/pkg/compiler"
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/evaluator"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/schema"
)

const RulesetExt = ".ruleset"
const TestExt = ".test.json"
const SchemaExt = ".schema"

const floatEpsilon = 1e-9

type testCase struct {
	Name     string                      `json:"name"`
	Rule     string                      `json:"rule"`
	Input    core.ValueMap               `json:"input"`
	Expected *evaluator.EvaluationResult `json:"expected"`
	Err      json.RawMessage             `json:"err"`
	Strict   bool                        `json:"strict"`
}

type Suite struct {
	RulesetPath string
	TestPath    string
	SchemaPath  string
}

type CaseResult struct {
	Index    int
	Name     string
	Rule     string
	Failures []string
}

func (c *CaseResult) Passed() bool { return len(c.Failures) == 0 }

func (c *CaseResult) Label() string {
	if c.Name != "" {
		return c.Name
	}
	return fmt.Sprintf("case #%d", c.Index+1)
}

type SuiteResult struct {
	Suite
	Error   error
	Cases   []CaseResult
	Skipped int
}

type Options struct {
	SchemaFiles []string
	Filter      *regexp.Regexp
	// strict requires outputs and emitted signals to match exactly, so a
	// missing "outputs" or "emitted_signals" means none are expected
	Strict bool
}

func Discover(paths []string) ([]Suite, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}

	seen := map[string]bool{}
	var suites []Suite
	add := func(s Suite) {
		key, err := filepath.Abs(s.RulesetPath)
		if err != nil {
			key = filepath.Clean(s.RulesetPath)
		}
		if !seen[key] {
			seen[key] = true
			if schemaPath := strings.TrimSuffix(s.RulesetPath, RulesetExt) + SchemaExt; isFile(schemaPath) {
				s.SchemaPath = schemaPath
			}
			suites = append(suites, s)
		}
	}

	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}

		if !info.IsDir() {
			s, err := suiteForFile(p)
			if err != nil {
				return nil, err
			}
			add(s)
			continue
		}

		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				if path != p && (strings.HasPrefix(name, ".") || name == "node_modules") {
					return filepath.SkipDir
				}
				return nil
			}
			if !isRulesetFile(path) {
				return nil
			}
			if testPath, ok := findTestFile(path); ok {
				add(Suite{RulesetPath: path, TestPath: testPath})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	sort.Slice(suites, func(i, j int) bool { return suites[i].RulesetPath < suites[j].RulesetPath })
	return suites, nil
}

func isRulesetFile(path string) bool {
	return filepath.Ext(path) == RulesetExt
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func findTestFile(rulesetPath string) (string, bool) {
	candidate := strings.TrimSuffix(rulesetPath, filepath.Ext(rulesetPath)) + TestExt
	return candidate, isFile(candidate)
}

func suiteForFile(path string) (Suite, error) {
	if strings.HasSuffix(path, TestExt) {
		base := strings.TrimSuffix(path, TestExt)
		if isFile(base + RulesetExt) {
			return Suite{RulesetPath: base + RulesetExt, TestPath: path}, nil
		}
		return Suite{}, fmt.Errorf("%s: no matching ruleset file (expected %s%s)", path, base, RulesetExt)
	}

	testPath, ok := findTestFile(path)
	if !ok {
		base := strings.TrimSuffix(path, filepath.Ext(path))
		return Suite{}, fmt.Errorf("%s: no test file found (expected %s%s)", path, base, TestExt)
	}
	return Suite{RulesetPath: path, TestPath: testPath}, nil
}

func loadCases(path string) ([]testCase, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cases []testCase
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cases); err != nil {
		return nil, fmt.Errorf("%s: invalid test file: %w", path, err)
	}
	return cases, nil
}

func Run(s Suite, opts Options) SuiteResult {
	res := SuiteResult{Suite: s}

	src, err := os.ReadFile(s.RulesetPath)
	if err != nil {
		res.Error = err
		return res
	}

	schemas, err := loadSchemas(s, opts.SchemaFiles)
	if err != nil {
		res.Error = err
		return res
	}

	c := compiler.NewCompiler()
	c.Schemas = schemas
	ruleset, err := c.Compile(string(src))
	if err != nil {
		res.Error = &CompileError{Err: err}
		return res
	}

	cases, err := loadCases(s.TestPath)
	if err != nil {
		res.Error = err
		return res
	}

	ev := evaluator.NewEvaluator(ruleset)
	rules := ev.GetRuleNames()
	sort.Strings(rules)

	for i, c := range cases {
		cr := CaseResult{Index: i, Name: c.Name}
		if opts.Filter != nil && !opts.Filter.MatchString(cr.Label()) {
			res.Skipped++
			continue
		}
		runCase(ev, rules, c, opts.Strict, &cr)
		res.Cases = append(res.Cases, cr)
	}

	return res
}

func loadSchemas(s Suite, files []string) (*schema.Set, error) {
	paths := slices.Clone(files)
	if s.SchemaPath != "" && !containsPath(paths, s.SchemaPath) {
		paths = append(paths, s.SchemaPath)
	}
	if len(paths) == 0 {
		return nil, nil
	}
	return schema.Load(paths...)
}

func containsPath(paths []string, path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return slices.Contains(paths, path)
	}
	return slices.ContainsFunc(paths, func(p string) bool {
		a, err := filepath.Abs(p)
		return err == nil && a == abs
	})
}

type CompileError struct{ Err error }

func (e *CompileError) Error() string { return e.Err.Error() }
func (e *CompileError) Unwrap() error { return e.Err }

func runCase(ev *evaluator.Evaluator, rules []string, c testCase, strict bool, cr *CaseResult) {
	failf := func(format string, args ...any) {
		cr.Failures = append(cr.Failures, fmt.Sprintf(format, args...))
	}

	ruleName := c.Rule
	switch {
	case ruleName != "":
		if !slices.Contains(rules, ruleName) {
			failf("unknown rule %q (available: %s)", ruleName, strings.Join(rules, ", "))
			return
		}
	case len(rules) == 1:
		ruleName = rules[0]
	case len(rules) == 0:
		failf("ruleset contains no rules")
		return
	default:
		failf("ruleset has %d rules (%s): set \"rule\" on the case", len(rules), strings.Join(rules, ", "))
		return
	}
	cr.Rule = ruleName

	strict = strict || c.Strict

	wantErr, errSubstr, err := parseErrExpectation(c.Err)
	if err != nil {
		failf("%v", err)
		return
	}

	input := c.Input
	if input == nil {
		input = core.ValueMap{}
	}

	// every diagnostic, so that any of them can be expected; recording them
	// changes nothing else
	ev.Diagnostics = diag.Policy{MinLevel: diag.LevelNote, Limit: -1}
	result, evalErr := evaluate(ev, ruleName, input)

	// an evaluation that aborts has no outputs to check
	if evalErr != nil {
		switch {
		case !wantErr:
			failf("evaluation error: %v", evalErr)
		case errSubstr != "" && !strings.Contains(evalErr.Error(), errSubstr):
			failf("error mismatch:\n  expected to contain: %q\n  actual:              %q", errSubstr, evalErr.Error())
		}
		return
	}

	// "err" also matches an error diagnostic, as it would abort evaluation in strict mode
	consumed := make([]bool, len(result.Diagnostics))
	if wantErr {
		var errs []string
		matched := false
		for i, d := range result.Diagnostics {
			if d.Level < diag.LevelError {
				continue
			}
			msg := (&diag.AbortError{Diagnostic: d}).Error()
			if strings.Contains(msg, errSubstr) {
				consumed[i], matched = true, true
				break
			}
			errs = append(errs, msg)
		}
		switch {
		case matched:
		case len(errs) == 0:
			failf("expected an evaluation error, got none")
		default:
			failf("error mismatch:\n  expected to contain: %q\n  actual:              %q", errSubstr, strings.Join(errs, "; "))
		}
	}

	expected := c.Expected
	if expected == nil {
		if wantErr {
			return
		}
		expected = &evaluator.EvaluationResult{}
	}

	for _, want := range expected.Diagnostics {
		found := false
		for i, d := range result.Diagnostics {
			if !consumed[i] && matchesDiagnostic(want, d) {
				consumed[i], found = true, true
				break
			}
		}
		if !found {
			failf("diagnostic not reported:\n  expected: %s\n  actual:   %s", renderDiagnostic(want), renderDiagnostics(result.Diagnostics))
		}
	}

	// an error nobody expected fails the case, even though evaluation went on
	for i, d := range result.Diagnostics {
		if !consumed[i] && d.Level >= diag.LevelError {
			failf("unexpected diagnostic: %s", renderDiagnostic(d))
		}
	}

	if expected.DroppedDiagnostics != result.DroppedDiagnostics {
		failf("dropped diagnostics: expected %d, got %d", expected.DroppedDiagnostics, result.DroppedDiagnostics)
	}

	if !strict && len(expected.Outputs) == 0 && len(expected.Signals) == 0 && len(expected.Diagnostics) == 0 {
		failf(`case has no expectations: set "expected" or "err"`)
		return
	}

	checkOutputs(expected.Outputs, result.Outputs, strict, failf)
	checkSignals(expected.Signals, result.Signals, strict, failf)
}

// Reports whether got matches the expected diagnostic want. A field left empty
// in want matches anything, and want's message is a substring of got's.
func matchesDiagnostic(want, got diag.Diagnostic) bool {
	if want.Level != 0 && want.Level != got.Level {
		return false
	}
	if want.Origin != "" && want.Origin != got.Origin {
		return false
	}
	return strings.Contains(got.Message, want.Message)
}

func renderDiagnostic(d diag.Diagnostic) string {
	var fields []string
	add := func(key, value string) {
		if value != "" {
			fields = append(fields, fmt.Sprintf("%q:%s", key, render(value)))
		}
	}
	if d.Level != 0 {
		add("level", d.Level.String())
	}
	add("message", d.Message)
	add("origin", d.Origin)
	return "{" + strings.Join(fields, ",") + "}"
}

func renderDiagnostics(ds []diag.Diagnostic) string {
	parts := make([]string, len(ds))
	for i, d := range ds {
		parts[i] = renderDiagnostic(d)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func checkOutputs(want, got map[string]any, strict bool, failf func(string, ...any)) {
	for _, key := range sortedKeys(want) {
		g, ok := got[key]
		if !ok {
			failf("output %q:\n  expected: %s\n  actual:   <undefined>", key, render(want[key]))
			continue
		}
		if !equal(want[key], g) {
			failf("output %q:\n  expected: %s\n  actual:   %s", key, render(want[key]), render(g))
		}
	}

	if !strict {
		return
	}
	for _, key := range sortedKeys(got) {
		if _, ok := want[key]; !ok {
			failf("unexpected output %q: %s", key, render(got[key]))
		}
	}
}

func checkSignals(want, got []nir.EmittedSignal, strict bool, failf func(string, ...any)) {
	if want == nil {
		want = []nir.EmittedSignal{}
	}
	if got == nil {
		got = []nir.EmittedSignal{}
	}

	if strict {
		if !equal(want, got) {
			failf("emitted_signals:\n  expected: %s\n  actual:   %s", render(want), render(got))
		}
		return
	}

	j := 0
	for i := range want {
		for j < len(got) && !equal(want[i], got[j]) {
			j++
		}
		if j == len(got) {
			failf("emitted_signals: expected %s to be emitted (in the listed order)\n  actual: %s", render(want[i]), render(got))
			return
		}
		j++
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func evaluate(ev *evaluator.Evaluator, rule string, input core.ValueMap) (res *evaluator.EvaluationResult, err error) {
	// guard against panics so a single bad case cannot abort the run
	defer func() {
		if r := recover(); r != nil {
			res, err = nil, fmt.Errorf("panic: %v", r)
		}
	}()
	return ev.EvaluateRule(rule, input)
}

func parseErrExpectation(raw json.RawMessage) (bool, string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, "", nil
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b, "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return true, s, nil
	}
	return false, "", errors.New(`"err" must be a boolean or a string`)
}

func equal(want, got any) bool {
	a, errA := normalize(want)
	b, errB := normalize(got)
	if errA != nil || errB != nil {
		return false
	}
	return deepEqual(a, b)
}

func normalize(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func deepEqual(a, b any) bool {
	switch av := a.(type) {
	case float64:
		bv, ok := b.(float64)
		if !ok {
			return false
		}
		if av == bv {
			return true
		}
		diff := math.Abs(av - bv)
		scale := math.Max(1, math.Max(math.Abs(av), math.Abs(bv)))
		return diff <= floatEpsilon*scale
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !deepEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, x := range av {
			y, ok := bv[k]
			if !ok || !deepEqual(x, y) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}

func render(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(data)
}
