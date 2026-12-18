package strings

import (
	"strings"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func replace() types.Func {
	return types.Func{
		Name:        "replace",
		Description: "Replaces all occurrences of a substring with a replacement string.",
		Args: []types.ArgSpec{
			{
				Name:        "str",
				Description: "The input string.",
				Type:        types.StringType,
				Required:    true,
			},
			{
				Name:        "old",
				Description: "The substring to replace.",
				Type:        types.StringType,
				Required:    true,
			},
			{
				Name:        "new",
				Description: "The replacement string.",
				Type:        types.StringType,
				Required:    true,
			},
		},
		ReturnType: types.StringType,
		Fn:         replaceImpl,
		Pure:       true,
	}
}

func replaceImpl(args []core.Value) (core.Value, error) {
	str := args[0]
	old := args[1]
	new := args[2]
	if str.IsUndefined() || old.IsUndefined() || new.IsUndefined() {
		return core.U(), nil
	}
	strVal, ok := str.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'str' argument, got %v", str.Type())
	}
	oldVal, ok := old.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'old' argument, got %v", old.Type())
	}
	newVal, ok := new.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'new' argument, got %v", new.Type())
	}
	return core.V(strings.ReplaceAll(strVal, oldVal, newVal)), nil
}
