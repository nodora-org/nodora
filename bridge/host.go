package main

/*
#include <stdlib.h>

// Invokes the host function fn_id. args is a JSON array, owned by the engine
// and valid only during the call. Trailing arguments that are undefined are
// left out, any other undefined value is null.
//
// The result is a {"data": ...} / {"error": "..."} JSON envelope, allocated with
// NodoraAlloc and freed by the engine. An envelope with neither field returns
// undefined.
//
// Called on the thread that called NodoraEvaluate, possibly on several threads
// at once, and may call back into the engine. Exceptions must not escape it.
typedef char* (*NodoraHostFn)(long long fn_id, const char* args);

static inline char* nodoraCallHost(NodoraHostFn fn, long long fn_id, const char* args) {
	return fn(fn_id, args);
}
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"unsafe"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/host"
)

// NodoraAlloc allocates the buffer a host function returns its result in.
//
//export NodoraAlloc
func NodoraAlloc(size C.longlong) unsafe.Pointer {
	if size <= 0 {
		return nil
	}
	return C.malloc(C.size_t(size))
}

// NodoraEngineRegisterFunction registers a host function, described by a JSON
// host.FuncSpec, in an engine. fnID is passed back to cb, so that one cb can
// serve many functions. cb must stay valid until the engine and all of its
// evaluators are destroyed, and their evaluations have finished.
//
//export NodoraEngineRegisterFunction
func NodoraEngineRegisterFunction(engineID C.longlong, specJSON *C.char, fnID C.longlong, cb C.NodoraHostFn) *C.char {
	e, found := getEngine(engineID)
	if !found {
		return failMsg(engineNotFound)
	}
	if cb == nil {
		return failMsg("callback is required")
	}

	var spec host.FuncSpec
	if err := json.Unmarshal([]byte(C.GoString(specJSON)), &spec); err != nil {
		return failMsg("failed to parse function spec: " + err.Error())
	}

	err := host.Register(e.registry, spec, func(args []core.Value) (core.Value, error) {
		argsJSON, err := encodeHostArgs(args)
		if err != nil {
			return core.U(), err
		}

		in := C.CString(string(argsJSON))
		defer C.free(unsafe.Pointer(in))

		out := C.nodoraCallHost(cb, fnID, in)
		if out == nil {
			return core.U(), diag.Haltf("host function returned a null response")
		}
		defer C.free(unsafe.Pointer(out))

		return decodeHostResult([]byte(C.GoString(out)))
	})
	if err != nil {
		return fail(err)
	}
	return ok(true)
}

func encodeHostArgs(args []core.Value) ([]byte, error) {
	for len(args) > 0 && args[len(args)-1].IsUndefined() {
		args = args[:len(args)-1]
	}

	raw := make([]any, len(args))
	for i := range args {
		if containsLambda(args[i]) {
			// the ruleset was compiled against a spec that allows it: a fault
			return nil, diag.Haltf("argument %d: lambdas cannot be passed to host functions", i+1)
		}
		raw[i] = args[i].ToRaw()
	}

	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to encode arguments: %w", err)
	}
	return b, nil
}

// Decodes a host function's reply; see host.Error for the protocol.
func decodeHostResult(b []byte) (core.Value, error) {
	var res struct {
		Data json.RawMessage `json:"data"`
		host.Error
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return core.U(), diag.Haltf("malformed host function response: %w", err)
	}
	if err := res.Err(); err != nil {
		return core.U(), err
	}
	if res.Data == nil {
		return core.U(), nil
	}

	var val core.Value
	if err := json.Unmarshal(res.Data, &val); err != nil {
		return core.U(), diag.Haltf("malformed host function response: %w", err)
	}
	return val, nil
}

func containsLambda(v core.Value) bool {
	switch raw := v.Raw.(type) {
	case core.Value:
		return containsLambda(raw)
	case *core.Lambda:
		return true
	case []core.Value:
		for _, item := range raw {
			if containsLambda(item) {
				return true
			}
		}
	case core.ValueMap:
		for _, item := range raw {
			if containsLambda(item) {
				return true
			}
		}
	}
	return false
}
