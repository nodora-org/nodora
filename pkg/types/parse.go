package types

import (
	"fmt"
	"strings"
)

// Parses the textual form of a type, as written in host function specs:
// "string", "number", "bool", "object", "any", "array", "array<T>"
// and unions such as "string|number". Forms nest, eg. "array<string|array<number>>".
func Parse(s string) (Type, error) {
	s = strings.TrimSpace(s)

	parts, err := splitUnion(s)
	if err != nil {
		return nil, err
	}
	if len(parts) > 1 {
		members := make([]Type, len(parts))
		for i, part := range parts {
			if members[i], err = Parse(part); err != nil {
				return nil, err
			}
		}
		return NewUnionType(members...), nil
	}

	if inner, ok := strings.CutPrefix(s, "array<"); ok {
		inner, ok = strings.CutSuffix(inner, ">")
		if !ok {
			return nil, fmt.Errorf("invalid array type: %s", s)
		}
		elem, err := Parse(inner)
		if err != nil {
			return nil, err
		}
		return NewArrayType(elem), nil
	}

	switch s {
	case "string":
		return StringType, nil
	case "number":
		return NumberType, nil
	case "bool":
		return BoolType, nil
	case "object":
		return ObjectType, nil
	case "any":
		return AnyType, nil
	case "null":
		return NullType, nil
	case "array":
		return NewArrayType(AnyType), nil
	case "":
		return nil, fmt.Errorf("missing type")
	default:
		return nil, fmt.Errorf("unknown type: %s", s)
	}
}

// splits on the '|' separators that are not nested inside angle brackets
func splitUnion(s string) ([]string, error) {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<':
			depth++
		case '>':
			if depth--; depth < 0 {
				return nil, fmt.Errorf("unbalanced '>' in type: %s", s)
			}
		case '|':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced '<' in type: %s", s)
	}
	return append(parts, s[start:]), nil
}
