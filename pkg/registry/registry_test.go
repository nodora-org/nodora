package registry_test

import (
	"fmt"
	"sync"
	"testing"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/registry"
	"nodora.org/nodora/pkg/types"
)

func fn(name string) func() types.Func {
	return func() types.Func {
		return types.Func{
			Name:       name,
			ReturnType: types.AnyType,
			Fn:         func([]core.Value) (core.Value, error) { return core.U(), nil },
		}
	}
}

func TestRegistration(t *testing.T) {
	fn, exists := registry.Global().Get("", "is_defined")
	if !exists {
		t.Error("Expected 'is_defined' function to be registered in 'core' namespace")
	}
	if fn.Name != "is_defined" {
		t.Errorf("Expected function name 'is_defined', got '%s'", fn.Name)
	}
	if fn.Namespace != "" {
		t.Errorf("Expected empty namespace', got '%s'", fn.Namespace)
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
				if err := r.Register("concurrent", fn(fmt.Sprintf("f%d_%d", g, i))); err != nil {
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
	if err := a.Register("scoped", fn("f")); err != nil {
		t.Fatal(err)
	}
	if !a.Exists("scoped", "f") || b.Exists("scoped", "f") || registry.Global().Exists("scoped", "f") {
		t.Error("function must be visible in its own registry only")
	}
	if err := b.Register("scoped", fn("f")); err != nil {
		t.Errorf("same name in another registry: %v", err)
	}

	if !a.Exists("", "is_defined") {
		t.Error("built-in functions must be visible")
	}
	if err := a.Register("", fn("is_defined")); err == nil {
		t.Error("built-in functions must not be replaceable")
	}

	if err := a.Register("", fn("extra")); err != nil {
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
