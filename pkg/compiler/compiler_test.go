package compiler_test

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"nodora.org/nodora/internal/parser"
	"nodora.org/nodora/internal/semantics"
	"nodora.org/nodora/pkg/compiler"
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/registry"
	_ "nodora.org/nodora/pkg/registry/all"
	"nodora.org/nodora/pkg/types"
)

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

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func expectEqual(t *testing.T, got, want any) {
	t.Helper()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}

// a registry with a single function, custom::f, counting its calls
func customRegistry(t *testing.T, pure bool, result core.Value) (*registry.Registry, *int) {
	t.Helper()
	calls := new(int)
	r := registry.New()
	err := r.Register("custom", func() types.Func {
		return types.Func{
			Name:       "f",
			Args:       []types.ArgSpec{{Name: "n", Type: types.NumberType, Required: true}},
			ReturnType: types.NumberType,
			Pure:       pure,
			Fn: func([]core.Value) (core.Value, error) {
				*calls++
				return result, nil
			},
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, calls
}

func TestCompile(t *testing.T) {
	ruleset := compile(t, `
		signal Alert(level, message)
		signal Done()
		rule A { out x = input.x out y = input.y }
		rule B { emit Alert(1, "m") emit Done() }
	`, nil)

	if _, ok := ruleset.Metadata["version"]; !ok {
		t.Error("the version must be recorded")
	}
	expectEqual(t, ruleset.Signals, map[string]nir.Signal{
		"Alert": {Params: []nir.Param{{Name: "level"}, {Name: "message"}}},
		"Done":  {Params: []nir.Param{}},
	})
	if len(ruleset.Rules) != 2 {
		t.Fatalf("got %d rules, want 2", len(ruleset.Rules))
	}
	a := ruleset.Rules["A"]
	if len(a.Outputs) != 2 || a.Outputs["x"] == a.Outputs["y"] {
		t.Errorf("unexpected outputs: %v", a.Outputs)
	}
	if b := ruleset.Rules["B"]; len(b.Outputs) != 0 || len(b.Ops) != 2 {
		t.Errorf("unexpected rule: %s", toJSON(t, b))
	}
}

// Callers tell errors apart by type.
func TestErrors(t *testing.T) {
	c := compiler.NewCompiler()

	ruleset, err := c.Compile("rule R {\n  out x = \n}")
	var parseErr *parser.ParserError
	if !errors.As(err, &parseErr) {
		t.Fatalf("got %T, want a parser error", err)
	}
	if parseErr.Pos.Line != 3 {
		t.Errorf("got line %d, want 3", parseErr.Pos.Line)
	}
	if ruleset != nil {
		t.Error("a failed compilation must not return a ruleset")
	}

	ruleset, err = c.Compile("rule R {\n  out x = a\n  out y = b\n}")
	var semErr *semantics.SemanticErrors
	if !errors.As(err, &semErr) {
		t.Fatalf("got %T, want semantic errors", err)
	}
	if semErr.Count() != 2 {
		t.Errorf("got %d errors, want all 2: %v", semErr.Count(), err)
	}
	if ruleset != nil {
		t.Error("a failed compilation must not return a ruleset")
	}

	// a compiler can be reused after an error
	if _, err := c.Compile(`rule R { out x = 1 }`); err != nil {
		t.Error(err)
	}
}

// All of the passes have to run, and in the right order, to get here.
func TestOptimization(t *testing.T) {
	ruleset := compile(t, `
		const K = 2
		rule R {
			unused = input.y
			a = K * 3
			b = a + 1
			out x = b
		}
	`, nil)

	rule := ruleset.Rules["R"]
	if len(rule.Ops) != 1 || rule.Symslots != 2 {
		t.Fatalf("got %s, want a single op and slot besides the input", toJSON(t, rule))
	}
	op := rule.Ops[0]
	imm, ok := op.Args[0].Expr.(*nir.ImmExpr)
	if op.Kind != nir.OpCopy || !ok || !core.SafeEquals(imm.Value, core.V(7)) {
		t.Errorf("got %s, want a copy of 7", toJSON(t, op))
	}
	if op.Out == nil || *op.Out != rule.Outputs["x"].Sym {
		t.Errorf("the output must refer to the remapped slot: %s", toJSON(t, rule))
	}
}

func TestPureFunctionsAreFolded(t *testing.T) {
	r, calls := customRegistry(t, true, core.V(5))
	ruleset := compile(t, `rule R { out x = custom::f(1) + 1 }`, r)

	if *calls == 0 {
		t.Error("a pure function must be run at compile time")
	}
	if s := toJSON(t, ruleset); strings.Contains(s, `"custom"`) {
		t.Errorf("the call must be folded: %s", s)
	}
}

func TestImpureFunctionsAreNotRun(t *testing.T) {
	r, calls := customRegistry(t, false, core.V(5))
	ruleset := compile(t, `rule R { out x = custom::f(1) out y = arrays::map([1], |n| custom::f(n)) }`, r)

	if *calls != 0 {
		t.Error("an impure function must not be run at compile time")
	}
	if n := strings.Count(toJSON(t, ruleset), `"ns":"custom"`); n != 2 {
		t.Errorf("got %d calls, want both to be kept", n)
	}
}

func TestRegistry(t *testing.T) {
	r, _ := customRegistry(t, false, core.V(5))
	const call = `rule R { out x = custom::f(1) }`

	compile(t, call, r)
	compile(t, `rule R { out x = len(input.xs) }`, r) // built-in functions are available

	tests := []struct {
		name, src, want string
		registry        *registry.Registry
	}{
		{"global", call, "undefined function 'custom::f'", nil},
		{"other registry", call, "undefined function 'custom::f'", registry.New()},
		{"argument count", `rule R { out x = custom::f() }`, "expects 1 arguments, got 0", r},
		{"argument type", `rule R { out x = custom::f("a") }`, "requires 'n' to be of type number, got string", r},
		{"return type", `rule R { out x = custom::f(1) + "a" }`, "number", r},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := compiler.NewCompiler()
			c.Registry = tt.registry
			_, err := c.Compile(tt.src)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want %q", err, tt.want)
			}
		})
	}

	// the zero value uses the global registry
	if _, err := (&compiler.Compiler{}).Compile(`rule R { out x = len(input.xs) }`); err != nil {
		t.Error(err)
	}
}

const sample = `
	signal S(a, b)
	const LIMIT = 10
	rule R {
		items = arrays::filter(input.items, |it| it.price > LIMIT)
		o = { "z": input.z, "a": [1, input.a], "m": null }
		out count = len(items)
		out first = o.a[0]
		out o2 = o
		out kind = match input.kind {
			"x" => 1,
			_   => 2
		}
		emit S(len(items), o) when input.notify
	}
	rule Q { out v = input["k"] }
`

func TestDeterministic(t *testing.T) {
	want := toJSON(t, compile(t, sample, nil))
	for range 50 {
		if got := toJSON(t, compile(t, sample, nil)); got != want {
			t.Fatalf("output differs:\n%s\n%s", want, got)
		}
	}
}

// Compiled rulesets are stored as JSON, which must lose nothing.
func TestJSONRoundTrip(t *testing.T) {
	want := toJSON(t, compile(t, sample, nil))
	var loaded nir.Ruleset
	if err := json.Unmarshal([]byte(want), &loaded); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, toJSON(t, loaded), want)
	if err := loaded.Prepare(); err != nil {
		t.Errorf("a loaded ruleset must be valid: %v", err)
	}
}

func TestConcurrentCompile(t *testing.T) {
	c := compiler.NewCompiler()
	want := toJSON(t, compile(t, sample, nil))
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				ruleset, err := c.Compile(sample)
				if err != nil {
					t.Error(err)
					return
				}
				if b, err := json.Marshal(ruleset); err != nil || string(b) != want {
					t.Errorf("got %s, %v", b, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
