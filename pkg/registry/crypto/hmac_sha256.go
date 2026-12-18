package crypto

import (
	"crypto/hmac"
	_sha256 "crypto/sha256"
	"encoding/hex"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func hmacSha256() types.Func {
	return types.Func{
		Name:        "hmac_sha256",
		Description: "Computes an HMAC-SHA256 message authentication code, returned as a hex string.",
		Args: []types.ArgSpec{
			{Name: "key", Description: "The secret key.", Type: types.StringType, Required: true},
			{Name: "msg", Description: "The message to authenticate.", Type: types.StringType, Required: true},
		},
		ReturnType: types.StringType,
		Fn:         hmacSha256Impl,
		Pure:       true,
	}
}

func hmacSha256Impl(args []core.Value) (core.Value, error) {
	keyv := args[0]
	msgv := args[1]
	if keyv.IsUndefined() || msgv.IsUndefined() {
		return core.U(), nil
	}
	key, ok := keyv.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'key' argument, got %v", keyv.Type())
	}
	msg, ok := msgv.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'msg' argument, got %v", msgv.Type())
	}
	mac := hmac.New(_sha256.New, []byte(key))
	_, err := mac.Write([]byte(msg))
	if err != nil {
		return core.U(), diag.Fail("%w", err)
	}

	return core.V(hex.EncodeToString(mac.Sum(nil))), nil
}
