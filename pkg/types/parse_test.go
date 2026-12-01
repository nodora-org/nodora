package types_test

import (
	"testing"

	"nodora.org/nodora/pkg/types"
)

func TestParse(t *testing.T) {
	str, num := types.StringType, types.NumberType
	tests := map[string]types.Type{
		"string":               str,
		" number ":             num,
		"bool":                 types.BoolType,
		"object":               types.ObjectType,
		"any":                  types.AnyType,
		"array":                types.NewArrayType(types.AnyType),
		"array<string>":        types.NewArrayType(str),
		"array<array<number>>": types.NewArrayType(types.NewArrayType(num)),
		"string|number":        types.NewUnionType(str, num),
		"string | number":      types.NewUnionType(str, num),
		"array<string|number>": types.NewArrayType(types.NewUnionType(str, num)),
		"array<string>|array<number>": types.NewUnionType(
			types.NewArrayType(str), types.NewArrayType(num)),
		"string|array<number|array<string>>": types.NewUnionType(str,
			types.NewArrayType(types.NewUnionType(num, types.NewArrayType(str)))),
	}
	for src, want := range tests {
		got, err := types.Parse(src)
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
		} else if !got.Equals(want) {
			t.Errorf("Parse(%q) = %v, want %v", src, got, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{
		"", " ", "str", "arrays", "array<", "array>", "array<>", "array<string",
		"array<string>>", "array<string>x", "string|", "|string", "array<string|>",
	} {
		if got, err := types.Parse(src); err == nil {
			t.Errorf("Parse(%q) = %v, want an error", src, got)
		}
	}
}
