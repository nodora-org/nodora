package evaluator_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"nodora.org/nodora/pkg/compiler"
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/evaluator"
	"nodora.org/nodora/pkg/host"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/registry"
	_ "nodora.org/nodora/pkg/registry/all"
	"nodora.org/nodora/pkg/schema"
)

// compiles src with r, nil being the global registry
func compile(t *testing.T, src string, r *registry.Registry) *nir.Ruleset {
	t.Helper()
	c := compiler.NewCompiler()
	c.Registry = r
	ruleset, err := c.Compile(src)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return ruleset
}

func newEvaluator(t *testing.T, src string) *evaluator.Evaluator {
	t.Helper()
	return evaluator.NewEvaluator(compile(t, src, nil))
}

func evaluate(t *testing.T, ev *evaluator.Evaluator, rule string, input map[string]any) *evaluator.EvaluationResult {
	t.Helper()
	in, err := core.NewValueMap(input)
	if err != nil {
		t.Fatalf("input: %v", err)
	}
	result, err := ev.EvaluateRule(rule, in)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	return result
}

func expectEqual(t *testing.T, got, want any) {
	t.Helper()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}

func expectError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want %q", err, want)
	}
}

// a registry with a single function, host::f
func hostRegistry(t *testing.T, fn func([]core.Value) (core.Value, error)) *registry.Registry {
	t.Helper()
	r := registry.New()
	spec := host.FuncSpec{Namespace: "host", Name: "f", ReturnType: "any"}
	if err := host.Register(r, spec, fn); err != nil {
		t.Fatal(err)
	}
	return r
}

func returning(v core.Value) func([]core.Value) (core.Value, error) {
	return func([]core.Value) (core.Value, error) { return v, nil }
}

func TestEvaluateRule(t *testing.T) {
	ev := newEvaluator(t, `
		rule Adult { out adult = input.age >= 18 }
		rule Echo  { out value = input.value }
	`)

	expectEqual(t, evaluate(t, ev, "Adult", map[string]any{"age": 18}).Outputs, map[string]any{"adult": true})
	expectEqual(t, evaluate(t, ev, "Adult", map[string]any{"age": 17}).Outputs, map[string]any{"adult": false})

	// outputs are plain Go values
	nested := map[string]any{"list": []any{1.0, "a", nil, true}}
	expectEqual(t, evaluate(t, ev, "Echo", map[string]any{"value": nested}).Outputs, map[string]any{"value": nested})

	// undefined outputs are left out, null ones are not
	expectEqual(t, evaluate(t, ev, "Echo", nil).Outputs, map[string]any{})
	expectEqual(t, evaluate(t, ev, "Echo", map[string]any{"value": nil}).Outputs, map[string]any{"value": nil})
}

func TestEvaluateRuleErrors(t *testing.T) {
	ev := newEvaluator(t, `rule R { out x = input.x }`)
	_, err := ev.EvaluateRule("Missing", core.ValueMap{})
	expectError(t, err, "rule not found: Missing")

	r := hostRegistry(t, func([]core.Value) (core.Value, error) { return core.U(), errors.New("boom") })
	ev = evaluator.NewEvaluator(compile(t, `
		signal S()
		rule Fails { emit S() out x = host::f() }
		rule Works { out x = input.x }
	`, r))
	ev.Registry = r
	ev.Diagnostics = diag.Policy{FailOn: diag.LevelError}
	ev.OnSignal("S", func([]any) error {
		t.Error("listeners must not be called when a rule fails")
		return nil
	})
	result, err := ev.EvaluateRule("Fails", core.ValueMap{})
	expectError(t, err, "host::f: boom")
	if result != nil {
		t.Errorf("got result %v, want none", result)
	}
	var abort *diag.AbortError
	if !errors.As(err, &abort) || abort.Diagnostic.Origin != "host::f" {
		t.Errorf("got error %v, want a *diag.AbortError from host::f", err)
	}

	// a failure does not affect later evaluations
	expectEqual(t, evaluate(t, ev, "Works", map[string]any{"x": 1}).Outputs, map[string]any{"x": 1.0})
}

func TestDiagnostics(t *testing.T) {
	r := hostRegistry(t, func([]core.Value) (core.Value, error) { return core.U(), errors.New("boom") })
	ev := evaluator.NewEvaluator(compile(t, `
		signal S()
		rule R {
			emit S()
			out failed = host::f()
			out ok = input.x + 1
			out mismatch = input.s * 2
			out ratio = input.x / input.zero
			out field = input.s.name
		}
	`, r))
	ev.Registry = r
	emitted := 0
	ev.OnSignal("S", func([]any) error { emitted++; return nil })

	input := map[string]any{"x": 1, "s": "a", "zero": 0}

	// by default only errors are recorded, and evaluation goes on
	result := evaluate(t, ev, "R", input)
	expectEqual(t, result.Outputs, map[string]any{"ok": 2.0})
	if emitted != 1 {
		t.Errorf("signal emitted %d times, want 1", emitted)
	}
	if len(result.Diagnostics) != 1 {
		t.Fatalf("got diagnostics %v, want one", result.Diagnostics)
	}
	d := result.Diagnostics[0]
	if d.Level != diag.LevelError || d.Message != "boom" || d.Origin != "host::f" {
		t.Errorf("got diagnostic %+v", d)
	}

	// lower levels are recorded on request, in evaluation order
	ev.Diagnostics = diag.Policy{MinLevel: diag.LevelNote}
	result = evaluate(t, ev, "R", input)
	var got []string
	for _, d := range result.Diagnostics {
		got = append(got, d.Level.String()+" "+d.Origin)
	}
	expectEqual(t, got, []string{"error host::f", "note mul", "warning div", "note s.name"})

	// aborting on a level stops at the first diagnostic at or above it,
	// the host error here
	ev.Diagnostics = diag.Policy{FailOn: diag.LevelWarning}
	in, _ := core.NewValueMap(input)
	_, err := ev.EvaluateRule("R", in)
	expectError(t, err, "host::f: boom")

	ev = newEvaluator(t, `rule R { out ratio = input.x / input.zero }`)
	ev.Diagnostics = diag.Policy{FailOn: diag.LevelWarning}
	in, _ = core.NewValueMap(map[string]any{"x": 1, "zero": 0})
	_, err = ev.EvaluateRule("R", in)
	expectError(t, err, "division of 1 by zero")
}

func TestDiagnosticsInLambda(t *testing.T) {
	ev := newEvaluator(t, `rule R { out xs = arrays::map(input.xs, |x| int(x)) }`)
	result := evaluate(t, ev, "R", map[string]any{"xs": []any{"1", "nope"}})
	expectEqual(t, result.Outputs, map[string]any{})
	if len(result.Diagnostics) != 1 || result.Diagnostics[0].Origin != "int" {
		t.Errorf("got diagnostics %v, want one from int", result.Diagnostics)
	}

	// an abort inside a lambda is not reported as a failure of the outer call
	ev.Diagnostics = diag.Policy{FailOn: diag.LevelError}
	in, _ := core.NewValueMap(map[string]any{"xs": []any{"nope"}})
	_, err := ev.EvaluateRule("R", in)
	var abort *diag.AbortError
	if !errors.As(err, &abort) || abort.Diagnostic.Origin != "int" {
		t.Errorf("got error %v, want a *diag.AbortError from int", err)
	}
}

func TestDiagnosticsCap(t *testing.T) {
	elems := strings.TrimSuffix(strings.Repeat("int(input.s), ", diag.DefaultLimit+5), ", ")
	ev := newEvaluator(t, "rule R { out xs = ["+elems+"] }")
	result := evaluate(t, ev, "R", map[string]any{"s": "nope"})
	if len(result.Diagnostics) != diag.DefaultLimit || result.DroppedDiagnostics != 5 {
		t.Errorf("got %d diagnostics, %d dropped", len(result.Diagnostics), result.DroppedDiagnostics)
	}

	ev.Diagnostics = diag.Policy{Limit: -1}
	result = evaluate(t, ev, "R", map[string]any{"s": "nope"})
	if len(result.Diagnostics) != diag.DefaultLimit+5 || result.DroppedDiagnostics != 0 {
		t.Errorf("no limit: got %d diagnostics, %d dropped", len(result.Diagnostics), result.DroppedDiagnostics)
	}
}

func TestInputSchema(t *testing.T) {
	set, err := schema.Compile(schema.Source{Name: "sample.schema", Content: "Sample { x: number }"})
	if err != nil {
		t.Fatal(err)
	}
	c := compiler.NewCompiler()
	c.Schemas = set
	ruleset, err := c.Compile(`
		signal S()
		rule Typed for Sample { emit S() out x = input.x }
		rule Untyped { out x = input.x }
	`)
	if err != nil {
		t.Fatal(err)
	}
	// the schemas go with the ruleset, as when it is loaded from a file
	data, err := json.Marshal(ruleset)
	if err != nil {
		t.Fatal(err)
	}
	var loaded nir.Ruleset
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}

	ev := evaluator.NewEvaluator(&loaded)
	calls := 0
	ev.OnSignal("S", func([]any) error { calls++; return nil })

	expectEqual(t, evaluate(t, ev, "Typed", map[string]any{"x": 1}).Outputs, map[string]any{"x": 1.0})

	// invalid input fails before the rule runs, so nothing is emitted
	_, err = ev.EvaluateRule("Typed", core.ValueMap{"x": core.V("1")})
	expectError(t, err, "input.x: expected number, got string")
	if calls != 1 {
		t.Errorf("listener called %d times, want once", calls)
	}
	var validationErr *schema.ValidationError
	if !errors.As(err, &validationErr) || validationErr.Schema != "Sample" {
		t.Errorf("want a ValidationError for Sample, got %v", err)
	}

	// rules without a schema take any input
	expectEqual(t, evaluate(t, ev, "Untyped", map[string]any{"x": "1"}).Outputs, map[string]any{"x": "1"})
}

func TestUnknownInputSchema(t *testing.T) {
	ev := evaluator.NewEvaluator(&nir.Ruleset{Rules: map[string]nir.Rule{"R": {Symslots: 1, Schema: "Missing"}}})
	_, err := ev.EvaluateRule("R", core.ValueMap{})
	expectError(t, err, `rule R: unknown schema "Missing"`)
}

func TestInvalidRuleset(t *testing.T) {
	ev := evaluator.NewEvaluator(&nir.Ruleset{Rules: map[string]nir.Rule{"R": {}}})
	for range 2 { // the error is remembered
		_, err := ev.EvaluateRule("R", core.ValueMap{})
		expectError(t, err, "symslots must be at least 1")
	}
}

// Slot buffers are pooled, so nothing may carry over between evaluations.
func TestEvaluationsAreIndependent(t *testing.T) {
	ev := newEvaluator(t, `
		rule Small { out a = input.a }
		rule Large {
			out a = input.a
			out b = input.b
			out c = input.c
			out sum = input.a + input.b + input.c
		}
	`)
	for range 100 {
		full := map[string]any{"a": 1, "b": 2, "c": 3}
		expectEqual(t, evaluate(t, ev, "Large", full).Outputs,
			map[string]any{"a": 1.0, "b": 2.0, "c": 3.0, "sum": 6.0})
		expectEqual(t, evaluate(t, ev, "Small", nil).Outputs, map[string]any{})
		expectEqual(t, evaluate(t, ev, "Large", map[string]any{"b": 5}).Outputs, map[string]any{"b": 5.0})
	}
}

// Compiled rules write every slot before reading it, other rulesets may not.
func TestUnwrittenSlotsAreUndefined(t *testing.T) {
	ev := evaluator.NewEvaluator(&nir.Ruleset{
		Rules: map[string]nir.Rule{
			"Write": {
				Symslots: 2,
				Ops: []nir.Op{{
					Kind: nir.OpCopy,
					Args: []nir.RawExpr{{Expr: &nir.ImmExpr{Value: core.V("stale")}}},
					Out:  core.IntPtr(1),
				}},
			},
			"Read": {Symslots: 2, Outputs: map[string]nir.Output{"x": {Sym: 1}}},
		},
	})
	for range 100 {
		evaluate(t, ev, "Write", nil)
		expectEqual(t, evaluate(t, ev, "Read", nil).Outputs, map[string]any{})
	}
}

func TestConcurrentEvaluation(t *testing.T) {
	ev := newEvaluator(t, `
		signal Sum(total)
		rule R {
			t = sum(arrays::map(input.xs, |x| x * input.by))
			out total = t
			emit Sum(t)
		}
	`)

	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			input := core.ValueMap{"xs": core.V([]int{1, 2, 3}), "by": core.V(g)}
			for range 200 {
				result, err := ev.EvaluateRule("R", input)
				if err != nil {
					t.Error(err)
					return
				}
				want := float64(6 * g)
				if result.Outputs["total"] != want || result.Signals[0].Args[0] != want {
					t.Errorf("got %v, %v, want %v", result.Outputs, result.Signals, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestEmittedSignals(t *testing.T) {
	ev := newEvaluator(t, `
		signal First(a, b)
		signal Second()
		rule R {
			emit First(input.x, "y")
			emit Second() when input.x > 10
		}
	`)

	expectEqual(t, evaluate(t, ev, "R", map[string]any{"x": 11}).Signals, []nir.EmittedSignal{
		{Name: "First", Args: []any{11.0, "y"}},
		{Name: "Second", Args: []any{}},
	})
	expectEqual(t, evaluate(t, ev, "R", map[string]any{"x": 10}).Signals, []nir.EmittedSignal{
		{Name: "First", Args: []any{10.0, "y"}},
	})

	none := newEvaluator(t, `rule R { out x = 1 }`)
	if signals := evaluate(t, none, "R", nil).Signals; signals == nil || len(signals) != 0 {
		t.Errorf("got %#v, want an empty, non-nil slice", signals)
	}
}

const signalRuleset = `
	signal A(x, y)
	signal B()
	rule R {
		out x = input.x
		emit A(input.x, 2)
		emit B()
	}
`

func TestOnSignal(t *testing.T) {
	ev := newEvaluator(t, signalRuleset)

	var calls []string
	var args []any
	ev.OnSignal("A", func(a []any) error {
		calls = append(calls, "A1")
		args = a
		return nil
	})
	ev.OnSignal("A", func([]any) error {
		calls = append(calls, "A2")
		return nil
	})
	ev.OnSignal("B", func([]any) error {
		calls = append(calls, "B")
		return nil
	})

	evaluate(t, ev, "R", map[string]any{"x": 1})
	expectEqual(t, calls, []string{"A1", "A2", "B"})
	expectEqual(t, args, []any{1.0, 2.0})
}

// Listeners are side effects: their failures must not affect the decision, nor
// keep other listeners from running.
func TestListenerFailures(t *testing.T) {
	ev := newEvaluator(t, signalRuleset)
	called := false
	ev.OnSignal("A", func([]any) error { panic("boom") })
	ev.OnSignal("A", func([]any) error { return errors.New("boom") })
	ev.OnSignal("B", func([]any) error {
		called = true
		return nil
	})

	result := evaluate(t, ev, "R", map[string]any{"x": 1})
	expectEqual(t, result.Outputs, map[string]any{"x": 1.0})
	if !called {
		t.Error("remaining listeners must be called")
	}
}

func TestListenerMayEvaluate(t *testing.T) {
	ev := newEvaluator(t, `
		signal S()
		rule Outer { out x = input.x emit S() }
		rule Inner { out x = input.x }
	`)
	var inner *evaluator.EvaluationResult
	ev.OnSignal("S", func([]any) error {
		var err error
		inner, err = ev.EvaluateRule("Inner", core.ValueMap{"x": core.V("inner")})
		return err
	})

	outer := evaluate(t, ev, "Outer", map[string]any{"x": "outer"})
	expectEqual(t, outer.Outputs, map[string]any{"x": "outer"})
	if inner == nil {
		t.Fatal("inner evaluation failed")
	}
	expectEqual(t, inner.Outputs, map[string]any{"x": "inner"})
}

func TestOnSignalNamed(t *testing.T) {
	ev := newEvaluator(t, signalRuleset)

	var got map[string]any
	err := ev.OnSignalNamed("A", func(args map[string]any) error {
		got = args
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	evaluate(t, ev, "R", map[string]any{"x": 1})
	expectEqual(t, got, map[string]any{"x": 1.0, "y": 2.0})

	err = ev.OnSignalNamed("Missing", func(map[string]any) error { return nil })
	expectError(t, err, `unknown signal "Missing"`)
}

// With a wait group, evaluation does not wait for listeners.
func TestSetWaitGroup(t *testing.T) {
	ev := newEvaluator(t, signalRuleset)
	var wg sync.WaitGroup
	ev.SetWaitGroup(&wg)

	release := make(chan struct{})
	ev.OnSignal("A", func([]any) error {
		<-release
		return nil
	})
	ev.OnSignal("B", func([]any) error { panic("boom") })

	evaluate(t, ev, "R", map[string]any{"x": 1}) // deadlocks if it waits

	waited := make(chan struct{})
	go func() {
		wg.Wait()
		close(waited)
	}()
	select {
	case <-waited:
		t.Error("the wait group must cover running listeners")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	<-waited
}

func TestTrace(t *testing.T) {
	ev := newEvaluator(t, `rule R { out big = input.x > 10 }`)
	if trace := evaluate(t, ev, "R", map[string]any{"x": 11}).Trace; trace != nil {
		t.Error("tracing must be off by default")
	}

	ev.Trace = true
	result := evaluate(t, ev, "R", map[string]any{"x": 11})
	expectEqual(t, result.Outputs, map[string]any{"big": true})
	if result.Trace == nil || result.Trace.RuleName != "R" || len(result.Trace.Root.Children) == 0 {
		t.Fatalf("incomplete trace: %+v", result.Trace)
	}

	// the trace must not be affected by the slot buffer being reused
	before := slices.Clone(result.Trace.Slots)
	evaluate(t, ev, "R", map[string]any{"x": 1})
	expectEqual(t, result.Trace.Slots, before)
}

func TestTraceOfFailure(t *testing.T) {
	r := hostRegistry(t, func([]core.Value) (core.Value, error) { return core.U(), errors.New("boom") })
	ev := evaluator.NewEvaluator(compile(t, `rule R { out x = host::f() }`, r))
	ev.Registry = r
	ev.Trace = true
	ev.Diagnostics = diag.Policy{FailOn: diag.LevelError}

	result, err := ev.EvaluateRule("R", core.ValueMap{})
	expectError(t, err, "host::f: boom")
	if result == nil || result.Trace == nil {
		t.Fatal("a failed evaluation must still be traced")
	}
	events := result.Trace.Root.Children
	if len(events) == 0 || events[len(events)-1].Err == nil {
		t.Error("the trace must record the error")
	}
}

func TestNames(t *testing.T) {
	ev := newEvaluator(t, `
		signal S1()
		signal S2()
		rule R1 { emit S1() }
		rule R2 { emit S2() }
	`)
	rules, signals := ev.GetRuleNames(), ev.GetSignalNames()
	slices.Sort(rules)
	slices.Sort(signals)
	expectEqual(t, rules, []string{"R1", "R2"})
	expectEqual(t, signals, []string{"S1", "S2"})
}

// One ruleset, evaluated side by side with different implementations of the
// functions it calls.
func TestRegistryPerEvaluator(t *testing.T) {
	real, mock := hostRegistry(t, returning(core.V("real"))), hostRegistry(t, returning(core.V("mock")))
	ruleset := compile(t, `rule R {
		out direct = host::f()
		out lambda = arrays::map(input.xs, |x| host::f())
	}`, real)

	expect := func(ev *evaluator.Evaluator, want string) {
		t.Helper()
		result := evaluate(t, ev, "R", map[string]any{"xs": []any{1}})
		expectEqual(t, result.Outputs, map[string]any{"direct": want, "lambda": []any{want}})
	}

	a, b := evaluator.NewEvaluator(ruleset), evaluator.NewEvaluator(ruleset)
	a.Registry, b.Registry = real, mock
	expect(a, "real")
	expect(b, "mock")
	expect(a, "real")

	// a ruleset loaded from JSON is no different
	raw, err := json.Marshal(ruleset)
	if err != nil {
		t.Fatal(err)
	}
	var loaded nir.Ruleset
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	c := evaluator.NewEvaluator(&loaded)
	c.Registry = mock
	expect(c, "mock")

	// the global registry is the default
	_, err = evaluator.NewEvaluator(ruleset).EvaluateRule("R", core.ValueMap{})
	expectError(t, err, "undefined function 'host::f'")
}
