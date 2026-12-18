package time

import (
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func add() types.Func {
	return types.Func{
		Name:        "add",
		Description: "Adds a duration to a timestamp. Duration uses shorthand suffixes (e.g. \"5m\", \"1h30m\", \"2d\").",
		Args: []types.ArgSpec{
			{Name: "ts", Description: "The timestamp in milliseconds.", Type: types.NumberType, Required: true},
			{Name: "duration", Description: "The duration string (e.g. \"5m\", \"1h30m\", \"2d\").", Type: types.StringType, Required: true},
		},
		ReturnType: types.NumberType,
		Fn:         addImpl,
		Pure:       true,
	}
}

func addImpl(args []core.Value) (core.Value, error) {
	ts := args[0]
	if ts.IsUndefined() {
		return core.U(), nil
	}
	ms, ok := ts.AsFloat()
	if !ok {
		return core.U(), diag.Note("expected number for 'ts' argument, got %v", ts.Type())
	}

	dur := args[1]
	if dur.IsUndefined() {
		return core.U(), nil
	}
	durStr, ok := dur.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'duration' argument, got %v", dur.Type())
	}

	d, err := parseDuration(durStr)
	if err != nil {
		return core.U(), diag.Fail("%w", err)
	}

	return core.V(ms + float64(d.Milliseconds())), nil
}
