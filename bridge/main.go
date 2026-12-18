package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"nodora.org/nodora/pkg/compiler"
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/evaluator"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/registry"
	_ "nodora.org/nodora/pkg/registry/all"
	"nodora.org/nodora/pkg/schema"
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

type engine struct {
	registry *registry.Registry
}

func newEngine() *engine {
	return &engine{registry: registry.New()}
}

func (e *engine) compile(src string, schemas *schema.Set) (*nir.Ruleset, error) {
	c := compiler.NewCompiler()
	c.Registry = e.registry
	c.Schemas = schemas
	return c.Compile(src)
}

func schemaSet(schemasJSON string) (*schema.Set, error) {
	if schemasJSON == "" {
		return nil, nil
	}

	errShape := errors.New(`schemas must be a JSON object of the form {"app.schema": "<source>"}`)
	dec := json.NewDecoder(bytes.NewReader([]byte(schemasJSON)))
	tok, err := dec.Token()
	if err != nil {
		return nil, errShape
	}
	if tok == nil {
		return nil, nil
	}
	if d, isDelim := tok.(json.Delim); !isDelim || d != '{' {
		return nil, errShape
	}

	var sources []schema.Source
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, errShape
		}
		name := tok.(string)
		var content string
		if err := dec.Decode(&content); err != nil {
			return nil, fmt.Errorf("schema %q must be a string", name)
		}
		sources = append(sources, schema.Source{Name: name, Content: content})
	}
	if _, err := dec.Token(); err != nil {
		return nil, errShape
	}
	if _, err := dec.Token(); err == nil {
		return nil, errShape
	}

	if len(sources) == 0 {
		return nil, nil
	}
	return schema.Compile(sources...)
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

//export NodoraNewEngine
func NodoraNewEngine() C.longlong {
	mu.Lock()
	defer mu.Unlock()
	nextID++
	engines[nextID] = newEngine()
	return C.longlong(nextID)
}

//export NodoraDestroyEngine
func NodoraDestroyEngine(engineID C.longlong) {
	mu.Lock()
	delete(engines, int64(engineID))
	mu.Unlock()
}

//export NodoraEngineCompile
func NodoraEngineCompile(engineID C.longlong, src *C.char) *C.char {
	return NodoraEngineCompileWithSchemas(engineID, src, nil)
}

//export NodoraEngineCompileWithSchemas
func NodoraEngineCompileWithSchemas(engineID C.longlong, src *C.char, schemasJSON *C.char) *C.char {
	e, found := getEngine(engineID)
	if !found {
		return failMsg(engineNotFound)
	}

	var schemas *schema.Set
	if schemasJSON != nil {
		var err error
		if schemas, err = schemaSet(C.GoString(schemasJSON)); err != nil {
			return fail(err)
		}
	}

	ruleset, err := e.compile(C.GoString(src), schemas)
	if err != nil {
		return fail(err)
	}
	return ok(ruleset)
}

//export NodoraEngineNewEvaluator
func NodoraEngineNewEvaluator(engineID C.longlong, rulesetJSON *C.char) *C.char {
	return newEvaluator(engineID, C.GoString(rulesetJSON), "")
}

//export NodoraEngineNewEvaluatorWithOptions
func NodoraEngineNewEvaluatorWithOptions(engineID C.longlong, rulesetJSON *C.char, optionsJSON *C.char) *C.char {
	var opts string
	if optionsJSON != nil {
		opts = C.GoString(optionsJSON)
	}
	return newEvaluator(engineID, C.GoString(rulesetJSON), opts)
}

func newEvaluator(engineID C.longlong, rulesetJSON, optionsJSON string) *C.char {
	e, found := getEngine(engineID)
	if !found {
		return failMsg(engineNotFound)
	}

	ev, err := e.newEvaluator(rulesetJSON)
	if err != nil {
		return fail(err)
	}
	if optionsJSON != "" {
		var opts evaluator.Options
		if err := json.Unmarshal([]byte(optionsJSON), &opts); err != nil {
			return failMsg("invalid evaluator options: " + err.Error())
		}
		ev.SetOptions(opts)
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
		var diagErr *diag.AbortError
		if errors.As(err, &diagErr) {
			return envelope(map[string]any{"error": err.Error(), "diagnostic": diagErr.Diagnostic})
		}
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
