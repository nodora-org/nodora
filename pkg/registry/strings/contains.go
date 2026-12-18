package strings

import (
	"strings"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func contains() types.Func {
	return types.Func{
		Name:        "contains",
		Description: "Returns true if the string contains the given substring.",
		Args: []types.ArgSpec{
			{
				Name:        "str",
				Description: "The string to search in.",
				Type:        types.StringType,
				Required:    true,
			},
			{
				Name:        "substr",
				Description: "The substring to search for.",
				Type:        types.StringType,
				Required:    true,
			},
		},
		ReturnType: types.BoolType,
		Fn:         containsImpl,
		Pure:       true,
	}
}

func containsImpl(args []core.Value) (core.Value, error) {
	str := args[0]
	substr := args[1]
	if str.IsUndefined() || substr.IsUndefined() {
		return core.U(), nil
	}
	strVal, ok := str.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'str' argument, got %v", str.Type())
	}
	substrVal, ok := substr.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'substr' argument, got %v", substr.Type())
	}
	return core.V(strings.Contains(strVal, substrVal)), nil
}
