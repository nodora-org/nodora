package math

import (
	"math"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func abs() types.Func {
	return types.Func{
		Name:        "abs",
		Description: "Returns the absolute value of a number.",
		Args:        []types.ArgSpec{{Name: "x", Description: "The number.", Type: types.NumberType, Required: true}},
		ReturnType:  types.NumberType,
		Fn:          absImpl,
		Pure:        true,
	}
}

func absImpl(args []core.Value) (core.Value, error) {
	x := args[0]
	if x.IsUndefined() {
		return core.U(), nil
	}
	xx, ok := x.AsFloat()
	if !ok {
		return core.U(), diag.Note("expected number for 'x' argument, got %v", x.Type())
	}
	return core.V(math.Abs(xx)), nil
}
