package schema

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"nodora.org/nodora/pkg/types"
)

type Source struct {
	Name    string
	Content string
}

// Holds the named types declared by one or more schema files.
type Set struct {
	types map[string]*types.RecordType
}

// Returns the named type, if declared.
func (s *Set) Lookup(name string) (*types.RecordType, bool) {
	if s == nil {
		return nil, false
	}
	t, ok := s.types[name]
	return t, ok
}

// Returns the declared type names, sorted.
func (s *Set) Names() []string {
	if s == nil {
		return nil
	}
	names := make([]string, 0, len(s.types))
	for name := range s.types {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Returns the named types and every named type they refer to.
func (s *Set) Subset(names ...string) (*Set, error) {
	out := &Set{types: map[string]*types.RecordType{}}
	var add func(t types.Type)
	add = func(t types.Type) {
		switch t := t.(type) {
		case *types.RecordType:
			if t.Name != "" {
				if _, ok := out.types[t.Name]; ok {
					return
				}
				out.types[t.Name] = t
			}
			for _, f := range t.Fields {
				add(f.Type)
			}
		case *types.ArrayType:
			add(t.Element)
		case *types.UnionType:
			for _, m := range t.Types {
				add(m)
			}
		}
	}
	for _, name := range names {
		r, ok := s.Lookup(name)
		if !ok {
			return nil, fmt.Errorf("unknown schema %q", name)
		}
		add(r)
	}
	return out, nil
}

// Reads and compiles schema files. All files share one namespace.
func Load(paths ...string) (*Set, error) {
	sources := make([]Source, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		sources = append(sources, Source{Name: p, Content: string(data)})
	}
	return Compile(sources...)
}

// Parses the sources and resolves named types across all of them.
func Compile(sources ...Source) (*Set, error) {
	var decls []*decl
	for _, src := range sources {
		file, err := parse(src)
		if err != nil {
			return nil, err
		}
		decls = append(decls, file...)
	}
	return build(decls)
}

func build(decls []*decl) (*Set, error) {
	declared := map[string]*decl{}
	for _, d := range decls {
		if _, err := types.Parse(d.name); err == nil {
			return nil, d.loc.errorf("%q is a builtin type and cannot be declared", d.name)
		}
		if prev, ok := declared[d.name]; ok {
			return nil, d.loc.errorf("type %q is already declared at %s", d.name, prev.loc)
		}
		declared[d.name] = d
	}

	r := &resolver{declared: declared, set: &Set{types: map[string]*types.RecordType{}}}

	// create every named record first, so references resolve in any order
	for _, d := range decls {
		r.set.types[d.name] = types.NewRecordType(d.name, nil)
	}
	if err := r.checkCycles(decls); err != nil {
		return nil, err
	}

	var errs []error
	for _, d := range decls {
		fields, err := r.fields(d.body)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		r.set.types[d.name].Fields = fields
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return r.set, nil
}

type resolver struct {
	declared map[string]*decl
	set      *Set
}

func (r *resolver) fields(obj *objectNode) (map[string]types.Field, error) {
	fields := make(map[string]types.Field, len(obj.fields))
	var errs []error
	for _, f := range obj.fields {
		if _, dup := fields[f.name]; dup {
			errs = append(errs, f.loc.errorf("duplicate field %q", f.name))
			continue
		}
		t, err := r.resolve(f.typ)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		fields[f.name] = types.Field{Type: t, Optional: f.optional}
	}
	return fields, errors.Join(errs...)
}

func (r *resolver) resolve(n typeNode) (types.Type, error) {
	switch n := n.(type) {
	case *nameNode:
		if t, ok := r.set.types[n.name]; ok {
			return t, nil
		}
		if t, err := types.Parse(n.name); err == nil {
			return t, nil
		}
		return nil, n.loc.errorf("unknown type %q", n.name)
	case *arrayNode:
		elem, err := r.resolve(n.elem)
		if err != nil {
			return nil, err
		}
		return types.NewArrayType(elem), nil
	case *unionNode:
		members := make([]types.Type, len(n.members))
		for i, m := range n.members {
			t, err := r.resolve(m)
			if err != nil {
				return nil, err
			}
			members[i] = t
		}
		return types.NewUnionType(members...), nil
	case *objectNode:
		fields, err := r.fields(n)
		if err != nil {
			return nil, err
		}
		return types.NewRecordType("", fields), nil
	default:
		panic(fmt.Sprintf("schema: unexpected node %T", n))
	}
}

// Rejects named types that refer to themselves, directly or through other named types.
func (r *resolver) checkCycles(decls []*decl) error {
	const (
		unvisited = iota
		visiting
		done
	)
	state := map[string]int{}

	var visit func(d *decl) error
	var walk func(n typeNode) error

	walk = func(n typeNode) error {
		switch n := n.(type) {
		case *nameNode:
			target, ok := r.declared[n.name]
			if !ok {
				return nil // builtin or unknown, reported when resolving
			}
			if state[target.name] == visiting {
				return n.loc.errorf("recursive type %q is not supported", target.name)
			}
			return visit(target)
		case *arrayNode:
			return walk(n.elem)
		case *unionNode:
			for _, m := range n.members {
				if err := walk(m); err != nil {
					return err
				}
			}
		case *objectNode:
			for _, f := range n.fields {
				if err := walk(f.typ); err != nil {
					return err
				}
			}
		}
		return nil
	}

	visit = func(d *decl) error {
		if state[d.name] == done {
			return nil
		}
		state[d.name] = visiting
		if err := walk(d.body); err != nil {
			return err
		}
		state[d.name] = done
		return nil
	}

	for _, d := range decls {
		if err := visit(d); err != nil {
			return err
		}
	}
	return nil
}
