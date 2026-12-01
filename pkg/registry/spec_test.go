package registry_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/registry"
)

func noop([]core.Value) (core.Value, error) { return core.U(), nil }

func TestRegisterSpec(t *testing.T) {
	r := registry.New()
	var spec registry.FuncSpec
	src := `{"namespace": "spec_test", "name": "f", "returnType": "array<string|number>",
		"args": [{"name": "a", "type": "string"}, {"name": "b", "type": "any", "required": false}]}`
	if err := json.Unmarshal([]byte(src), &spec); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterSpec(spec, noop); err != nil {
		t.Fatal(err)
	}

	fn, ok := r.Get("spec_test", "f")
	if !ok {
		t.Fatal("function not registered")
	}
	want := "spec_test::f(a: string, b: any?) -> array<union<string|number>>"
	if got := fn.Signature(); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if fn.Pure {
		t.Error("host functions must not be pure")
	}
	if err := r.RegisterSpec(spec, noop); err == nil {
		t.Error("expected an error registering a duplicate")
	}
}

func TestRegisterSpecInvalid(t *testing.T) {
	r := registry.New()
	tests := map[string]registry.FuncSpec{
		"name is required":     {ReturnType: "any"},
		"invalid returnType":   {Name: "f", ReturnType: "nope"},
		"invalid args[0].type": {Name: "f", ReturnType: "any", Args: []registry.FuncSpecArg{{Name: "a"}}},
	}
	for want, spec := range tests {
		spec.Namespace = "spec_invalid"
		err := r.RegisterSpec(spec, noop)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got error %v, want %q", err, want)
		}
	}
	if _, ok := r.GetNamespace("spec_invalid"); ok {
		t.Error("invalid specs must not create a namespace")
	}
}

// meaningful under -race; without it, the runtime may still detect map misuse
func TestConcurrentAccess(t *testing.T) {
	r := registry.New()
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := range 100 {
				spec := registry.FuncSpec{
					Namespace: "concurrent", Name: fmt.Sprintf("f%d_%d", g, i), ReturnType: "any",
				}
				if err := r.RegisterSpec(spec, noop); err != nil {
					t.Error(err)
				}
			}
		}()
		go func() {
			defer wg.Done()
			for range 100 {
				r.Get("concurrent", "f0_0")
				r.Namespaces()
				if ns, ok := r.GetNamespace("concurrent"); ok {
					for range ns.Funcs {
					}
				}
			}
		}()
	}
	wg.Wait()
	if ns, _ := r.GetNamespace("concurrent"); len(ns.Funcs) != 800 {
		t.Errorf("got %d functions, want 800", len(ns.Funcs))
	}
}

func TestScopes(t *testing.T) {
	a, b := registry.New(), registry.New()
	spec := registry.FuncSpec{Namespace: "scoped", Name: "f", ReturnType: "any"}
	if err := a.RegisterSpec(spec, noop); err != nil {
		t.Fatal(err)
	}
	if !a.Exists("scoped", "f") || b.Exists("scoped", "f") || registry.Global().Exists("scoped", "f") {
		t.Error("function must be visible in its own registry only")
	}
	if err := b.RegisterSpec(spec, noop); err != nil {
		t.Errorf("same name in another registry: %v", err)
	}

	if !a.Exists("", "is_defined") {
		t.Error("built-in functions must be visible")
	}
	override := registry.FuncSpec{Name: "is_defined", ReturnType: "any"}
	if err := a.RegisterSpec(override, noop); err == nil {
		t.Error("built-in functions must not be replaceable")
	}

	extra := registry.FuncSpec{Name: "extra", ReturnType: "any"}
	if err := a.RegisterSpec(extra, noop); err != nil {
		t.Fatal(err)
	}
	merged, _ := a.GetNamespace("")
	global, _ := registry.Global().GetNamespace("")
	if len(merged.Funcs) != len(global.Funcs)+1 {
		t.Errorf("got %d functions, want the %d global ones and 1 more", len(merged.Funcs), len(global.Funcs))
	}
	if got, want := len(a.Namespaces()), len(registry.Global().Namespaces())+1; got != want {
		t.Errorf("got %d namespaces, want %d", got, want)
	}
}
