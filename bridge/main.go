package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"sync"
	"unsafe"

	"nodora.org/nodora/pkg/compiler"
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/evaluator"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/registry"
	_ "nodora.org/nodora/pkg/registry/all"
)

var (
	mu         sync.Mutex
	engines    = make(map[int64]*engine)
	evaluators = make(map[int64]*evaluator.Evaluator)
	nextID     int64
)

func ok(data any) *C.char {
	return envelope(map[string]any{"data": data})
}

func fail(err error) *C.char {
	return envelope(map[string]any{"error": err.Error()})
}

func failMsg(msg string) *C.char {
	return envelope(map[string]any{"error": msg})
}

func envelope(m map[string]any) *C.char {
	b, err := json.Marshal(m)
	if err != nil {
		return C.CString(`{"error":"internal: failed to encode response"}`)
	}
	return C.CString(string(b))
}

// An engine compiles and evaluates rulesets, with the built-in functions and the
// host functions registered in it.
type engine struct {
	registry *registry.Registry
}

func newEngine() *engine {
	return &engine{registry: registry.New()}
}

func (e *engine) compile(src string) (*nir.Ruleset, error) {
	c := compiler.NewCompiler()
	c.Registry = e.registry
	return c.Compile(src)
}

func (e *engine) newEvaluator(rulesetJSON string) (*evaluator.Evaluator, error) {
	var ruleset nir.Ruleset
	if err := json.Unmarshal([]byte(rulesetJSON), &ruleset); err != nil {
		return nil, fmt.Errorf("failed to parse ruleset: %w", err)
	}
	ev := evaluator.NewEvaluator(&ruleset)
	ev.Registry = e.registry
	return ev, nil
}

const engineNotFound = "engine not found"

func getEngine(id C.longlong) (*engine, bool) {
	mu.Lock()
	defer mu.Unlock()
	e, found := engines[int64(id)]
	return e, found
}

// NodoraNewEngine creates an engine, which has the built-in functions and the host
// functions registered in it. Rulesets are compiled and evaluated by an engine.
//
//export NodoraNewEngine
func NodoraNewEngine() C.longlong {
	mu.Lock()
	defer mu.Unlock()
	nextID++
	engines[nextID] = newEngine()
	return C.longlong(nextID)
}

// NodoraDestroyEngine releases an engine. Its evaluators keep working, and calling
// its functions, until they are destroyed themselves.
//
//export NodoraDestroyEngine
func NodoraDestroyEngine(engineID C.longlong) {
	mu.Lock()
	delete(engines, int64(engineID))
	mu.Unlock()
}

//export NodoraEngineCompile
func NodoraEngineCompile(engineID C.longlong, src *C.char) *C.char {
	e, found := getEngine(engineID)
	if !found {
		return failMsg(engineNotFound)
	}

	ruleset, err := e.compile(C.GoString(src))
	if err != nil {
		return fail(err)
	}
	return ok(ruleset)
}

//export NodoraEngineNewEvaluator
func NodoraEngineNewEvaluator(engineID C.longlong, rulesetJSON *C.char) *C.char {
	e, found := getEngine(engineID)
	if !found {
		return failMsg(engineNotFound)
	}

	ev, err := e.newEvaluator(C.GoString(rulesetJSON))
	if err != nil {
		return fail(err)
	}

	mu.Lock()
	nextID++
	id := nextID
	evaluators[id] = ev
	mu.Unlock()

	return ok(id)
}

//export NodoraEvaluate
func NodoraEvaluate(id C.longlong, ruleName *C.char, inputJSON *C.char) *C.char {
	mu.Lock()
	ev, found := evaluators[int64(id)]
	mu.Unlock()
	if !found {
		return failMsg("evaluator not found")
	}

	var input core.ValueMap
	in := C.GoString(inputJSON)
	if in != "" {
		if err := json.Unmarshal([]byte(in), &input); err != nil {
			return failMsg("failed to parse input: " + err.Error())
		}
	}
	if input == nil {
		input = core.ValueMap{}
	}

	result, err := ev.EvaluateRule(C.GoString(ruleName), input)
	if err != nil {
		return fail(err)
	}
	return ok(result)
}

//export NodoraDestroyEvaluator
func NodoraDestroyEvaluator(id C.longlong) {
	mu.Lock()
	delete(evaluators, int64(id))
	mu.Unlock()
}

//export NodoraFree
func NodoraFree(p *C.char) {
	C.free(unsafe.Pointer(p))
}

func main() {}
