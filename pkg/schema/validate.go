package schema

import (
	"fmt"
	"strconv"
	"strings"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/types"
)

type Validator struct {
	name string
	root *checker
}

func NewValidator(t *types.RecordType) *Validator {
	c := &compiler{records: map[*types.RecordType]*checker{}}
	return &Validator{name: t.Name, root: c.compile(t)}
}

// Checks the input against the type. Fields the type does not list
// are allowed. Every mismatch is reported in a *ValidationError.
func (v *Validator) Validate(input core.ValueMap) error {
	if v.root.matchRecord(input) {
		return nil
	}
	var errs []*FieldError
	v.root.collectRecord(input, nil, &errs)
	return &ValidationError{Schema: v.name, Errors: errs}
}

type ValidationError struct {
	Schema string
	Errors []*FieldError
}

func (e *ValidationError) Error() string {
	var b strings.Builder
	b.WriteString("input does not match schema " + e.Schema + ":")
	for _, fe := range e.Errors {
		b.WriteString("\n  " + fe.Error())
	}
	return b.String()
}

func (e *ValidationError) Unwrap() []error {
	errs := make([]error, len(e.Errors))
	for i, fe := range e.Errors {
		errs[i] = fe
	}
	return errs
}

type FieldError struct {
	Path     Path
	Expected types.Type
	Got      string
}

func (e *FieldError) Missing() bool { return e.Expected == nil }

func (e *FieldError) Error() string {
	if e.Missing() {
		return e.Path.String() + ": missing required field"
	}
	return fmt.Sprintf("%s: expected %s, got %s", e.Path, e.Expected, e.Got)
}

// each segment is a field name (string) or an array index (int)
type Path []any

func (p Path) String() string {
	var b strings.Builder
	b.WriteString("input")
	for _, seg := range p {
		switch seg := seg.(type) {
		case int:
			b.WriteString("[" + strconv.Itoa(seg) + "]")
		case string:
			b.WriteString(selector(seg))
		}
	}
	return b.String()
}

func (p Path) with(seg any) Path {
	return append(p[:len(p):len(p)], seg)
}

type checkKind uint8

const (
	checkAny checkKind = iota
	checkString
	checkNumber
	checkBool
	checkNull
	checkObject
	checkRecord
	checkArray
	checkUnion
)

type checker struct {
	typ     types.Type // reported in errors
	kind    checkKind
	fields  []fieldChecker
	elem    *checker
	members []*checker
}

type fieldChecker struct {
	name     string
	optional bool
	check    *checker
}

type compiler struct {
	records map[*types.RecordType]*checker
}

func (c *compiler) compile(t types.Type) *checker {
	switch t := t.(type) {
	case *types.RecordType:
		if ch, ok := c.records[t]; ok {
			return ch
		}
		ch := &checker{typ: t, kind: checkRecord}
		if t.Name != "" {
			c.records[t] = ch
		}
		for _, name := range t.FieldNames() {
			f := t.Fields[name]
			ch.fields = append(ch.fields, fieldChecker{name: name, optional: f.Optional, check: c.compile(f.Type)})
		}
		return ch
	case *types.ArrayType:
		return &checker{typ: t, kind: checkArray, elem: c.compile(t.Element)}
	case *types.UnionType:
		ch := &checker{typ: t, kind: checkUnion}
		for _, m := range t.Types {
			ch.members = append(ch.members, c.compile(m))
		}
		return ch
	case *types.SimpleType:
		switch t.Kind() {
		case types.StringKind:
			return &checker{typ: t, kind: checkString}
		case types.NumberKind:
			return &checker{typ: t, kind: checkNumber}
		case types.BoolKind:
			return &checker{typ: t, kind: checkBool}
		case types.NullKind:
			return &checker{typ: t, kind: checkNull}
		case types.ObjectKind:
			return &checker{typ: t, kind: checkObject}
		case types.AnyKind:
			return &checker{typ: t, kind: checkAny}
		}
	}
	// sets only hold the types above
	panic(fmt.Sprintf("schema: type %s cannot be checked", t))
}

func (c *checker) match(v core.Value) bool {
	switch c.kind {
	case checkAny:
		return true
	case checkString:
		_, ok := v.AsString()
		return ok
	case checkNumber:
		_, ok := v.AsFloat()
		return ok
	case checkBool:
		_, ok := v.AsBool()
		return ok
	case checkNull:
		return v.IsNull()
	case checkObject:
		_, ok := v.AsObject()
		return ok
	case checkRecord:
		obj, ok := v.AsObject()
		return ok && c.matchRecord(obj)
	case checkArray:
		arr, ok := v.AsArray()
		if !ok {
			return false
		}
		for _, elem := range arr {
			if !c.elem.match(elem) {
				return false
			}
		}
		return true
	case checkUnion:
		for _, m := range c.members {
			if m.match(v) {
				return true
			}
		}
	}
	return false
}

func (c *checker) matchRecord(obj core.ValueMap) bool {
	for i := range c.fields {
		f := &c.fields[i]
		v, ok := obj[f.name]
		if !ok || v.IsUndefined() {
			if !f.optional {
				return false
			}
			continue
		}
		if !f.check.match(v) {
			return false
		}
	}
	return true
}

func (c *checker) collect(v core.Value, path Path, errs *[]*FieldError) {
	// when the value has the right shape, report the fields inside it that
	// are wrong rather than the whole value
	switch c.kind {
	case checkRecord:
		if obj, ok := v.AsObject(); ok {
			c.collectRecord(obj, path, errs)
			return
		}
	case checkArray:
		if arr, ok := v.AsArray(); ok {
			for i, elem := range arr {
				if !c.elem.match(elem) {
					c.elem.collect(elem, path.with(i), errs)
				}
			}
			return
		}
	}
	*errs = append(*errs, &FieldError{Path: path, Expected: c.typ, Got: kindOf(v)})
}

func (c *checker) collectRecord(obj core.ValueMap, path Path, errs *[]*FieldError) {
	for i := range c.fields {
		f := &c.fields[i]
		v, ok := obj[f.name]
		if !ok || v.IsUndefined() {
			if !f.optional {
				*errs = append(*errs, &FieldError{Path: path.with(f.name)})
			}
			continue
		}
		if !f.check.match(v) {
			f.check.collect(v, path.with(f.name), errs)
		}
	}
}

func kindOf(v core.Value) string {
	if v.IsNull() {
		return "null"
	}
	switch v.Raw.(type) {
	case string:
		return "string"
	case bool:
		return "bool"
	case []core.Value:
		return "array"
	case core.ValueMap:
		return "object"
	case *core.Lambda:
		return "lambda"
	}
	if _, ok := v.AsFloat(); ok {
		return "number"
	}
	return fmt.Sprintf("%T", v.Raw)
}
