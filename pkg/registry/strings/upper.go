package strings

import (
	"strings"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func upper() types.Func {
	return types.Func{
		Name:        "upper",
		Description: "Converts a string to uppercase.",
		Args: []types.ArgSpec{
			{
				Name:        "str",
				Description: "The string to convert.",
				Type:        types.StringType,
				Required:    true,
			},
		},
		ReturnType: types.StringType,
		Fn:         upperImpl,
		Pure:       true,
	}
}

func upperImpl(args []core.Value) (core.Value, error) {
	str := args[0]
	if str.IsUndefined() {
		return core.U(), nil
	}
	strVal, ok := str.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'str' argument, got %v", str.Type())
	}
	return core.V(strings.ToUpper(strVal)), nil
}
