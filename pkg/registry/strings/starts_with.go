package strings

import (
	"strings"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func startsWith() types.Func {
	return types.Func{
		Name:        "starts_with",
		Description: "Returns true if the string starts with the given prefix.",
		Args: []types.ArgSpec{
			{
				Name:        "str",
				Description: "The string to check.",
				Type:        types.StringType,
				Required:    true,
			},
			{
				Name:        "prefix",
				Description: "The prefix to look for.",
				Type:        types.StringType,
				Required:    true,
			},
		},
		ReturnType: types.BoolType,
		Fn:         startsWithImpl,
		Pure:       true,
	}
}

func startsWithImpl(args []core.Value) (core.Value, error) {
	str := args[0]
	prefix := args[1]
	if str.IsUndefined() || prefix.IsUndefined() {
		return core.U(), nil
	}
	strVal, ok := str.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'str' argument, got %v", str.Type())
	}
	prefixVal, ok := prefix.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'prefix' argument, got %v", prefix.Type())
	}
	return core.V(strings.HasPrefix(strVal, prefixVal)), nil
}
