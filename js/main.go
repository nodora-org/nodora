//go:build js && wasm

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"syscall/js"

	"nodora.org/nodora/internal/ast"
	"nodora.org/nodora/internal/parser"
	"nodora.org/nodora/internal/semantics"
	"nodora.org/nodora/pkg/compiler"
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/evaluator"
	"nodora.org/nodora/pkg/host"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/registry"
	_ "nodora.org/nodora/pkg/registry/all"
	"nodora.org/nodora/pkg/schema"
)

var (
	evaluators  = make(map[int]*evaluator.Evaluator)
	evaluatorID = 0

	engines  = make(map[int]*engine)
	engineID = 0
)

func main() {
	js.Global().Set("__nodoraCreateEngine", js.FuncOf(createEngine))
	js.Global().Set("__nodoraDestroyEngine", js.FuncOf(destroyEngine))
	js.Global().Set("__nodoraCompile", js.FuncOf(compile))
	js.Global().Set("__nodoraCreateEvaluator", js.FuncOf(createEvaluator))
	js.Global().Set("__nodoraEvaluate", js.FuncOf(evaluateRule))
	js.Global().Set("__nodoraOnSignal", js.FuncOf(registerCallback))
	js.Global().Set("__nodoraDestroy", js.FuncOf(destroyEvaluator))
	js.Global().Set("__nodoraRegisterFunction", js.FuncOf(registerFunction))

	select {} // keep alive
}

func createEngine(this js.Value, args []js.Value) any {
	engineID++
	engines[engineID] = newEngine()
	return js.ValueOf(engineID)
}

func destroyEngine(this js.Value, args []js.Value) any {
	if len(args) < 1 {
		return errorObject("expected arguments: engineId")
	}

	delete(engines, args[0].Int())

	return js.Undefined()
}

// An engine compiles and evaluates rulesets, with the built-in functions and the
// JS functions registered in it.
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

func schemaSet(v js.Value) (*schema.Set, error) {
	if v.IsUndefined() || v.IsNull() {
		return nil, nil
	}
	if v.Type() != js.TypeObject {
		return nil, errors.New("schemas must be an object mapping names to schema sources")
	}
	keys := js.Global().Get("Object").Call("keys", v)
	if keys.Length() == 0 {
		return nil, nil
	}
	sources := make([]schema.Source, keys.Length())
	for i := range sources {
		name := keys.Index(i).String()
		content := v.Get(name)
		if content.Type() != js.TypeString {
			return nil, fmt.Errorf("schema %q must be a string", name)
		}
		sources[i] = schema.Source{Name: name, Content: content.String()}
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

func getEngine(id int) (*engine, error) {
	e, ok := engines[id]
	if !ok {
		return nil, fmt.Errorf("engine not found: %d", id)
	}
	return e, nil
}

func getEvaluator(id int) (*evaluator.Evaluator, error) {
	ev, ok := evaluators[id]
	if !ok {
		return nil, fmt.Errorf("evaluator not found: %d", id)
	}
	return ev, nil
}

func compile(this js.Value, args []js.Value) any {
	if len(args) < 2 {
		return errorObject("expected arguments: engineId, src")
	}

	e, err := getEngine(args[0].Int())
	if err != nil {
		return errorObject(err.Error())
	}

	var schemas *schema.Set
	if len(args) > 2 {
		if schemas, err = schemaSet(args[2]); err != nil {
			return compileErrorObject(err)
		}
	}

	ruleset, err := e.compile(args[1].String(), schemas)
	if err != nil {
		return compileErrorObject(err)
	}

	return marshalJS(ruleset)
}

func createEvaluator(this js.Value, args []js.Value) any {
	if len(args) < 2 {
		return errorObject("expected arguments: engineId, rulesetJSON")
	}

	e, err := getEngine(args[0].Int())
	if err != nil {
		return errorObject(err.Error())
	}

	ev, err := e.newEvaluator(args[1].String())
	if err != nil {
		return errorObject(err.Error())
	}
	if len(args) > 2 && !args[2].IsUndefined() {
		var opts evaluator.Options
		if err := unmarshalJS(args[2], &opts); err != nil {
			return errorObject("invalid evaluator options: " + err.Error())
		}
		ev.SetOptions(opts)
	}

	evaluatorID++
	id := evaluatorID
	evaluators[id] = ev

	return js.ValueOf(id)
}

func evaluateRule(this js.Value, args []js.Value) any {
	if len(args) < 3 {
		return errorObject("expected arguments: evaluatorId, ruleName, input")
	}

	ev, err := getEvaluator(args[0].Int())
	if err != nil {
		return errorObject(err.Error())
	}

	ruleName := args[1].String()
	result, err := ev.EvaluateRule(ruleName, jsToValueMap(args[2]))
	if err != nil {
		var validationErr *schema.ValidationError
		if errors.As(err, &validationErr) {
			return validationErrorObject(ruleName, validationErr)
		}
		var diagErr *diag.AbortError
		if errors.As(err, &diagErr) {
			return evaluationErrorObject(err, diagErr.Diagnostic)
		}
		return errorObject(err.Error())
	}

	return marshalJS(result)
}

func registerCallback(this js.Value, args []js.Value) any {
	if len(args) < 3 {
		return errorObject("expected arguments: evaluatorId, signalName, callback")
	}

	ev, err := getEvaluator(args[0].Int())
	if err != nil {
		return errorObject(err.Error())
	}

	signalName := args[1].String()
	callback := args[2]
	ev.OnSignal(signalName, func(args []any) error {
		jsArgs := make([]any, len(args))
		for i, arg := range args {
			jsArgs[i] = js.ValueOf(arg)
		}
		callback.Invoke(jsArgs...)
		return nil
	})

	return js.Undefined()
}

func destroyEvaluator(this js.Value, args []js.Value) any {
	if len(args) < 1 {
		return errorObject("expected arguments: evaluatorId")
	}

	delete(evaluators, args[0].Int())

	return js.Undefined()
}

func registerFunction(this js.Value, args []js.Value) any {
	if len(args) < 3 {
		return errorObject("expected arguments: engineId, spec, callback")
	}

	e, err := getEngine(args[0].Int())
	if err != nil {
		return errorObject(err.Error())
	}

	spec := args[1]
	callback := args[2]

	var fnSpec host.FuncSpec
	if err := unmarshalJS(spec, &fnSpec); err != nil {
		return errorObject("failed to parse function spec: " + err.Error())
	}

	fn := func(fnArgs []core.Value) (result core.Value, err error) {
		defer func() {
			if r := recover(); r != nil {
				result, err = core.U(), diag.Haltf("JS function '%s' failed: %v", fnSpec.Name, r)
			}
		}()

		jsArgs := make([]any, len(fnArgs))
		for i, arg := range fnArgs {
			jsArgs[i] = valueToJS(arg)
		}

		reply := callback.Invoke(jsArgs...)
		if data := reply.Get("data"); !data.IsUndefined() {
			return jsToValue(data), nil
		}
		var r host.Error
		if err := unmarshalJS(reply, &r); err != nil {
			return core.U(), diag.Haltf("malformed host function response: %w", err)
		}
		return core.U(), r.Err()
	}

	if err := host.Register(e.registry, fnSpec, fn); err != nil {
		return errorObject(err.Error())
	}

	return js.Undefined()
}

func marshalJS(v any) any {
	data, err := json.Marshal(v)
	if err != nil {
		return errorObject("failed to encode result: " + err.Error())
	}
	return js.Global().Get("JSON").Call("parse", string(data))
}

func unmarshalJS(v js.Value, dst any) error {
	data := js.Global().Get("JSON").Call("stringify", v)
	if data.Type() != js.TypeString {
		return fmt.Errorf("cannot encode a JS %s as JSON", v.Type())
	}
	return json.Unmarshal([]byte(data.String()), dst)
}

func errorObject(message string) any {
	return js.ValueOf(map[string]any{"error": message})
}

func compileErrorObject(err error) any {
	fields := map[string]any{"message": err.Error()}

	var syntaxErr *parser.ParserError
	var semanticErrs *semantics.SemanticErrors
	schemaErrs := schema.Errors(err)
	switch {
	case len(schemaErrs) > 0:
		messages := make([]string, len(schemaErrs))
		list := make([]any, len(schemaErrs))
		for i, e := range schemaErrs {
			messages[i] = e.Error()
			list[i] = map[string]any{
				"message": e.Message,
				"schema":  e.File,
				"span":    spanObject(e.Span),
			}
		}
		fields["message"] = strings.Join(messages, "\n")
		fields["errors"] = list

	case errors.As(err, &syntaxErr):
		pos := syntaxErr.Pos
		fields["message"] = fmt.Sprintf("%d:%d: %s", pos.Line, pos.Col+1, syntaxErr.Message)
		fields["pos"] = map[string]any{"line": pos.Line, "col": pos.Col}

	case errors.As(err, &semanticErrs):
		messages := make([]string, len(semanticErrs.Errors))
		list := make([]any, len(semanticErrs.Errors))
		for i, e := range semanticErrs.Errors {
			messages[i] = e.Error()
			item := map[string]any{"message": e.Error()}

			var srcErr *semantics.SourceError
			if errors.As(e, &srcErr) {
				start := srcErr.Span.Start
				messages[i] = fmt.Sprintf("%d:%d: %s", start.Line, start.Col+1, srcErr.Message)
				item["message"] = srcErr.Message
				item["span"] = spanObject(srcErr.Span)
			}
			list[i] = item
		}
		fields["message"] = strings.Join(messages, "\n")
		fields["errors"] = list
	}

	return marshalJS(map[string]any{"error": fields})
}

func spanObject(s ast.Span) map[string]any {
	return map[string]any{
		"start": map[string]any{"line": s.Start.Line, "col": s.Start.Col},
		"end":   map[string]any{"line": s.End.Line, "col": s.End.Col},
	}
}

func evaluationErrorObject(err error, d diag.Diagnostic) any {
	return marshalJS(map[string]any{"error": map[string]any{
		"message":    err.Error(),
		"diagnostic": d,
	}})
}

func validationErrorObject(rule string, err *schema.ValidationError) any {
	fields := make([]any, len(err.Errors))
	for i, fe := range err.Errors {
		item := map[string]any{
			"path":     fe.Path.String(),
			"segments": []any(fe.Path),
			"missing":  fe.Missing(),
		}
		if !fe.Missing() {
			item["expected"] = fe.Expected.String()
			item["got"] = fe.Got
		}
		fields[i] = item
	}
	return marshalJS(map[string]any{"error": map[string]any{
		"message": err.Error(),
		"rule":    rule,
		"schema":  err.Schema,
		"fields":  fields,
	}})
}

// converts a JS object to core.ValueMap
func jsToValueMap(v js.Value) core.ValueMap {
	if v.IsNull() || v.IsUndefined() {
		return core.ValueMap{}
	}

	result := make(core.ValueMap)
	keys := js.Global().Get("Object").Call("keys", v)
	length := keys.Length()

	for i := range length {
		key := keys.Index(i).String()
		value := v.Get(key)
		result[key] = jsToValue(value)
	}

	return result
}

// converts a JS value to core.Value
func jsToValue(v js.Value) core.Value {
	switch v.Type() {
	case js.TypeNull:
		return core.V(nil)
	case js.TypeUndefined:
		return core.U()
	case js.TypeBoolean:
		return core.V(v.Bool())
	case js.TypeNumber:
		return core.V(v.Float())
	case js.TypeString:
		return core.V(v.String())
	case js.TypeObject:
		if v.InstanceOf(js.Global().Get("Array")) {
			length := v.Length()
			arr := make([]core.Value, length)
			for i := range length {
				arr[i] = jsToValue(v.Index(i))
			}
			return core.V(arr)
		}
		return core.V(jsToValueMap(v))
	default:
		return core.V(v.String())
	}
}

// converts a core.Value to a JS value
func valueToJS(v core.Value) js.Value {
	if v.IsUndefined() {
		return js.Undefined()
	}
	if v.Raw == nil {
		return js.Null()
	}

	switch val := v.Raw.(type) {
	case string:
		return js.ValueOf(val)
	case float64:
		return js.ValueOf(val)
	case bool:
		return js.ValueOf(val)
	case []core.Value:
		arr := js.Global().Get("Array").New(len(val))
		for i, item := range val {
			arr.SetIndex(i, valueToJS(item))
		}
		return arr
	case core.ValueMap:
		obj := js.Global().Get("Object").New()
		for k, item := range val {
			obj.Set(k, valueToJS(item))
		}
		return obj
	default:
		return js.ValueOf(fmt.Sprintf("%v", val))
	}
}
