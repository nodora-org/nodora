package types

import (
	"sort"
	"strings"
)

type Field struct {
	Type     Type
	Optional bool
}

type RecordType struct {
	Name   string
	Fields map[string]Field
}

func NewRecordType(name string, fields map[string]Field) *RecordType {
	return &RecordType{Name: name, Fields: fields}
}

func (t *RecordType) Field(name string) (Field, bool) {
	f, ok := t.Fields[name]
	return f, ok
}

func (t *RecordType) FieldNames() []string {
	names := make([]string, 0, len(t.Fields))
	for name := range t.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (t *RecordType) String() string {
	if t.Name != "" {
		return t.Name
	}
	parts := make([]string, 0, len(t.Fields))
	for _, name := range t.FieldNames() {
		f := t.Fields[name]
		opt := ""
		if f.Optional {
			opt = "?"
		}
		parts = append(parts, name+opt+": "+f.Type.String())
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func (t *RecordType) Equals(other Type) bool {
	o, ok := other.(*RecordType)
	if !ok {
		return false
	}
	if t == o {
		return true
	}
	if t.Name != o.Name || len(t.Fields) != len(o.Fields) {
		return false
	}
	for name, f := range t.Fields {
		of, ok := o.Fields[name]
		if !ok || f.Optional != of.Optional || !f.Type.Equals(of.Type) {
			return false
		}
	}
	return true
}

func (t *RecordType) IsAssignableFrom(other Type) bool {
	switch o := other.(type) {
	case nil:
		return false
	case *SimpleType:
		return o.kind == UnknownKind || o.kind == ObjectKind
	case *UnionType:
		for _, member := range o.Types {
			if t.IsAssignableFrom(member) {
				return true
			}
		}
		return false
	case *RecordType:
		if t == o {
			return true
		}
		for name, f := range t.Fields {
			of, ok := o.Fields[name]
			if !ok {
				if f.Optional {
					continue
				}
				return false
			}
			if !f.Type.IsAssignableFrom(of.Type) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (t *RecordType) Kind() TypeKind {
	return ObjectKind
}
