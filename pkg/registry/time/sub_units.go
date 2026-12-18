package time

import (
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func subUnits() types.Func {
	return types.Func{
		Name:        "sub_units",
		Description: "Subtracts a number of time units from a timestamp. Unit defaults to \"ms\" if not provided.",
		Args: []types.ArgSpec{
			{Name: "ts", Description: "The timestamp in milliseconds.", Type: types.NumberType, Required: true},
			{Name: "n", Description: "The number of units to subtract.", Type: types.NumberType, Required: true},
			{Name: "unit", Description: "The unit suffix (ms, s, m, h, d, w). Defaults to \"ms\".", Type: types.StringType, Required: false},
		},
		ReturnType: types.NumberType,
		Fn:         subUnitsImpl,
		Pure:       true,
	}
}

func subUnitsImpl(args []core.Value) (core.Value, error) {
	ts := args[0]
	if ts.IsUndefined() {
		return core.U(), nil
	}
	ms, ok := ts.AsFloat()
	if !ok {
		return core.U(), diag.Note("expected number for 'ts' argument, got %v", ts.Type())
	}

	nArg := args[1]
	if nArg.IsUndefined() {
		return core.U(), nil
	}
	n, ok := nArg.AsFloat()
	if !ok {
		return core.U(), diag.Note("expected number for 'n' argument, got %v", nArg.Type())
	}

	unit := "ms"
	if len(args) > 2 && !args[2].IsUndefined() {
		u, ok := args[2].AsString()
		if !ok {
			return core.U(), diag.Note("expected string for 'unit' argument, got %v", args[2].Type())
		}
		unit = u
	}

	d, err := unitToDuration(unit)
	if err != nil {
		return core.U(), diag.Fail("%w", err)
	}

	return core.V(ms - n*float64(d.Milliseconds())), nil
}
