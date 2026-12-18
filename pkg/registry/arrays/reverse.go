package arrays

import (
	"slices"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func reverse() types.Func {
	t := types.NewTypeVar("T")
	return types.Func{
		Name:        "reverse",
		Description: "Reverses the order of elements in an array.",
		Args: []types.ArgSpec{
			{Name: "arr", Description: "The array to reverse.", Type: types.NewArrayType(t), Required: true},
		},
		ReturnType: types.NewArrayType(t),
		Fn:         reverseImpl,
		Pure:       true,
	}
}

func reverseImpl(args []core.Value) (core.Value, error) {
	arr := args[0]
	if arr.IsUndefined() {
		return core.U(), nil
	}

	arrVal, ok := arr.AsArray()
	if !ok {
		return core.U(), diag.Note("expected %v for 'arr' argument, got %v",
			types.NewArrayType(types.AnyType),
			arr.Type(),
		)
	}

	result := slices.Clone(arrVal)
	slices.Reverse(result)
	return core.V(result), nil
}
