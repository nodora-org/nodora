package core

import (
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func sum() types.Func {
	return types.Func{
		Name:        "sum",
		Description: "Returns the sum of all numbers in the array.",
		Args: []types.ArgSpec{{
			Name:        "arr",
			Description: "An array of numbers to sum.",
			Type:        types.NewArrayType(types.NumberType),
			Required:    true,
		}},
		ReturnType: types.NumberType,
		Fn:         sumImpl,
		Pure:       true,
	}
}

func sumImpl(args []core.Value) (core.Value, error) {
	arr := args[0]
	if arr.IsUndefined() {
		return core.U(), nil
	}

	arrVal, ok := arr.AsArray()
	if !ok {
		return core.U(), diag.Note(
			"expected %v for 'arr' argument, got %v",
			types.NewArrayType(types.NumberType),
			arr.Type(),
		)
	}

	sum := float64(0)
	for _, item := range arrVal {
		if item.IsUndefined() {
			return core.U(), nil
		}
		val, ok := item.AsFloat()
		if !ok {
			return core.U(), diag.Note(
				"expected element of type number, got %v",
				item.Type(),
			)
		}
		sum += val
	}

	return core.V(sum), nil
}
