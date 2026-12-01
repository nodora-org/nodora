package registry

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"nodora.org/nodora/pkg/registry/core"
	"nodora.org/nodora/pkg/types"
)

type Registry struct {
	parent *Registry // nil for the global registry
	mu     sync.RWMutex
	ns     map[string]*types.Namespace
}

var registry *Registry

func init() {
	registry = newRegistry(nil)
	registry.Register("", core.GetFuncs()...)
}

func Global() *Registry {
	return registry
}

func New() *Registry {
	return newRegistry(Global())
}

func newRegistry(parent *Registry) *Registry {
	return &Registry{
		parent: parent,
		ns:     make(map[string]*types.Namespace),
	}
}

func (r *Registry) Namespaces() []string {
	var namespaces []string
	if r.parent != nil {
		namespaces = r.parent.Namespaces()
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for ns := range r.ns {
		if !slices.Contains(namespaces, ns) {
			namespaces = append(namespaces, ns)
		}
	}
	return namespaces
}

func (r *Registry) GetNamespace(namespace string) (*types.Namespace, bool) {
	result := &types.Namespace{Name: namespace, Funcs: map[string]*types.Func{}}
	found := false
	if r.parent != nil {
		if ns, ok := r.parent.GetNamespace(namespace); ok {
			result, found = ns, true
		}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if ns, ok := r.ns[namespace]; ok {
		maps.Copy(result.Funcs, ns.Funcs)
		found = true
	}
	if !found {
		return nil, false
	}
	return result, true
}

func (r *Registry) Exists(namespace, name string) bool {
	_, exists := r.Get(namespace, name)
	return exists
}

func (r *Registry) Get(namespace, name string) (*types.Func, bool) {
	if fn, ok := r.getOwn(namespace, name); ok {
		return fn, true
	}
	if r.parent != nil {
		return r.parent.Get(namespace, name)
	}
	return nil, false
}

func (r *Registry) getOwn(namespace, name string) (*types.Func, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if ns, ok := r.ns[namespace]; ok {
		fn, exists := ns.Funcs[name]
		return fn, exists
	}
	return nil, false
}

func (r *Registry) Register(namespace string, generators ...func() types.Func) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	ns, ok := r.ns[namespace]
	if !ok {
		ns = &types.Namespace{Name: namespace, Funcs: map[string]*types.Func{}}
	}
	for _, gen := range generators {
		f := gen()
		_, exists := ns.Funcs[f.Name]
		if exists || (r.parent != nil && r.parent.Exists(namespace, f.Name)) {
			return fmt.Errorf("function '%s' already registered in namespace '%s'", f.Name, namespace)
		}
		f.Namespace = namespace
		ns.Funcs[f.Name] = &f
		r.ns[namespace] = ns
	}
	return nil
}
