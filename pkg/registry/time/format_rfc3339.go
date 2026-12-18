package time

import (
	gotime "time"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func formatRFC3339() types.Func {
	return types.Func{
		Name:        "format_rfc3339",
		Description: "Formats a timestamp in milliseconds as an RFC3339 date string.",
		Args: []types.ArgSpec{
			{Name: "ts", Description: "The timestamp in milliseconds.", Type: types.NumberType, Required: true},
		},
		ReturnType: types.StringType,
		Fn:         formatRFC3339Impl,
		Pure:       true,
	}
}

func formatRFC3339Impl(args []core.Value) (core.Value, error) {
	v := args[0]
	if v.IsUndefined() {
		return core.U(), nil
	}
	ms, ok := v.AsFloat()
	if !ok {
		return core.U(), diag.Note("expected number for 'ts' argument, got %v", v.Type())
	}

	t := gotime.UnixMilli(core.ToInt64(ms)).UTC()
	return core.V(t.Format(gotime.RFC3339Nano)), nil
}
