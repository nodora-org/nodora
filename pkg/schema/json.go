package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"nodora.org/nodora/pkg/types"
)

func (s *Set) MarshalJSON() ([]byte, error) {
	out := make(map[string]any, len(s.types))
	for name, r := range s.types {
		obj, err := encodeRecord(r)
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", name, err)
		}
		out[name] = obj
	}
	return json.Marshal(out)
}

func encodeRecord(r *types.RecordType) (map[string]any, error) {
	fields := make(map[string]any, len(r.Fields))
	for name, f := range r.Fields {
		t, err := encodeType(f.Type)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", name, err)
		}
		field := map[string]any{"type": t}
		if f.Optional {
			field["optional"] = true
		}
		fields[name] = field
	}
	return map[string]any{"fields": fields}, nil
}

func encodeType(t types.Type) (any, error) {
	switch t := t.(type) {
	case *types.RecordType:
		if t.Name != "" {
			return t.Name, nil
		}
		return encodeRecord(t)
	case *types.ArrayType:
		elem, err := encodeType(t.Element)
		return map[string]any{"array": elem}, err
	case *types.UnionType:
		members := make([]any, len(t.Types))
		for i, m := range t.Types {
			var err error
			if members[i], err = encodeType(m); err != nil {
				return nil, err
			}
		}
		return map[string]any{"union": members}, nil
	case *types.SimpleType:
		if _, err := types.Parse(t.String()); err == nil {
			return t.String(), nil
		}
	}
	return nil, fmt.Errorf("type %s cannot be used in a schema", t)
}

func (s *Set) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	decls := make([]*decl, 0, len(raw))
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		at := loc{file: "schemas" + selector(name)}
		body, err := decodeObject(raw[name], at)
		if err != nil {
			return err
		}
		decls = append(decls, &decl{loc: at, name: name, body: body})
	}
	set, err := build(decls)
	if err != nil {
		return err
	}
	*s = *set
	return nil
}

func decodeObject(data json.RawMessage, at loc) (*objectNode, error) {
	var obj struct {
		Fields map[string]struct {
			Type     json.RawMessage `json:"type"`
			Optional bool            `json:"optional"`
		} `json:"fields"`
	}
	if err := decodeStrict(data, &obj); err != nil {
		return nil, at.errorf("invalid object type: %v", err)
	}
	if obj.Fields == nil {
		return nil, at.errorf(`object type must have "fields"`)
	}
	node := &objectNode{}
	for _, name := range slices.Sorted(maps.Keys(obj.Fields)) {
		f := obj.Fields[name]
		fieldAt := loc{file: at.file + selector(name)}
		if f.Type == nil {
			return nil, fieldAt.errorf(`field must have a "type"`)
		}
		t, err := decodeType(f.Type, fieldAt)
		if err != nil {
			return nil, err
		}
		node.fields = append(node.fields, fieldNode{loc: fieldAt, name: name, optional: f.Optional, typ: t})
	}
	return node, nil
}

func decodeType(data json.RawMessage, at loc) (typeNode, error) {
	var name string
	if err := json.Unmarshal(data, &name); err == nil {
		if name == "" {
			return nil, at.errorf("missing type name")
		}
		return &nameNode{loc: at, name: name}, nil
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil || len(obj) != 1 {
		return nil, at.errorf(`type must be a name or an object with one of "array", "union" or "fields", got %s`, data)
	}
	switch {
	case obj["array"] != nil:
		elem, err := decodeType(obj["array"], at)
		if err != nil {
			return nil, err
		}
		return &arrayNode{elem: elem}, nil
	case obj["union"] != nil:
		var raw []json.RawMessage
		if err := json.Unmarshal(obj["union"], &raw); err != nil || len(raw) == 0 {
			return nil, at.errorf("union must be a list of at least one type")
		}
		members := make([]typeNode, len(raw))
		for i, m := range raw {
			var err error
			if members[i], err = decodeType(m, at); err != nil {
				return nil, err
			}
		}
		return &unionNode{members: members}, nil
	case obj["fields"] != nil:
		return decodeObject(data, at)
	default:
		return nil, at.errorf(`type must be a name or an object with one of "array", "union" or "fields", got %s`, data)
	}
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func selector(name string) string {
	if isIdent(name) {
		return "." + name
	}
	return "[" + strconv.Quote(name) + "]"
}

func isIdent(s string) bool {
	if s == "" || !isIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentPart(s[i]) {
			return false
		}
	}
	return true
}
