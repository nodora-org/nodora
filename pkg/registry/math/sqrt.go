package math

import (
	"math"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func sqrt() types.Func {
	return types.Func{
		Name:        "sqrt",
		Description: "Returns the square root of x. Yields undefined for negative inputs.",
		Args:        []types.ArgSpec{{Name: "x", Description: "The number.", Type: types.NumberType, Required: true}},
		ReturnType:  types.NumberType,
		Fn:          sqrtImpl,
		Pure:        true,
	}
}

func sqrtImpl(args []core.Value) (core.Value, error) {
	x := args[0]
	if x.IsUndefined() {
		return core.U(), nil
	}
	xx, ok := x.AsFloat()
	if !ok {
		return core.U(), diag.Note("expected number for 'x' argument, got %v", x.Type())
	}
	if xx < 0 {
		return core.U(), diag.Warn("square root of negative number %v", xx)
	}
	return core.V(math.Sqrt(xx)), nil
}
