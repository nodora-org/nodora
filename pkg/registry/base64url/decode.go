package base64url

import (
	"encoding/base64"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func decode() types.Func {
	return types.Func{
		Name:        "decode",
		Description: "Decodes a URL-safe base64 encoded string.",
		Args:        []types.ArgSpec{{Name: "str", Description: "The base64url encoded string to decode.", Type: types.StringType, Required: true}},
		ReturnType:  types.StringType,
		Fn:          decodeImpl,
		Pure:        true,
	}
}

func decodeImpl(args []core.Value) (core.Value, error) {
	str := args[0]
	strVal, ok := str.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'str' argument, got %v", str.Type())
	}
	decoded, err := base64.URLEncoding.DecodeString(strVal)
	if err != nil {
		return core.U(), diag.Fail("invalid base64url: %w", err)
	}
	return core.V(string(decoded)), nil
}
