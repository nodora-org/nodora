package math

import (
	"math"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func ceil() types.Func {
	return types.Func{
		Name:        "ceil",
		Description: "Returns the smallest integer greater than or equal to x.",
		Args:        []types.ArgSpec{{Name: "x", Description: "The number to round up.", Type: types.NumberType, Required: true}},
		ReturnType:  types.NumberType,
		Fn:          ceilImpl,
		Pure:        true,
	}
}

func ceilImpl(args []core.Value) (core.Value, error) {
	x := args[0]
	if x.IsUndefined() {
		return core.U(), nil
	}
	xx, ok := x.AsFloat()
	if !ok {
		return core.U(), diag.Note("expected number for 'x' argument, got %v", x.Type())
	}
	return core.V(math.Ceil(xx)), nil
}
