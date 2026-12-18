package nir

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/registry"
	"nodora.org/nodora/pkg/schema"
	"nodora.org/nodora/pkg/types"
)

type Metadata map[string]any

type Ruleset struct {
	Metadata Metadata          `json:"meta"`
	Signals  map[string]Signal `json:"signals"`
	Rules    map[string]Rule   `json:"rules"`
	Schemas  *schema.Set       `json:"schemas,omitempty"`
}

func (p *Ruleset) GetSignal(name string) (*Signal, bool) {
	signal, exists := p.Signals[name]
	if !exists {
		return nil, false
	}
	return &signal, true
}

func (p *Ruleset) GetRule(name string) (*Rule, bool) {
	rule, exists := p.Rules[name]
	if !exists {
		return nil, false
	}
	return &rule, true
}

type Signal struct {
	Params []Param `json:"params"`
}

type Param struct {
	Name string `json:"name"`
}

type Output struct {
	Sym int `json:"sym"`
}

type Rule struct {
	Outputs  map[string]Output `json:"outputs"`
	Symslots int               `json:"symslots"`
	Ops      []Op              `json:"ops"`
	Schema   string            `json:"schema,omitempty"`
}

type EvaluationContext struct {
	// resolved functions, nil to look each call up in the global registry
	Funcs     Funcs
	Slots     []core.Value
	Emissions []EmittedSignal
	Tracer    Tracer
	Diag      diag.Sink
}

type Expr interface {
	Evaluate(ctx *EvaluationContext) (core.Value, error)
}

type RawExpr struct {
	Expr
}

func (w RawExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	if ctx.Tracer == nil {
		return w.Expr.Evaluate(ctx)
	}
	ctx.Tracer.Enter(TraceNode{Kind: NodeExpr, Expr: w.Expr})
	val, err := w.Expr.Evaluate(ctx)
	ctx.Tracer.Exit(val, err)
	return val, err
}

type ImmExpr struct {
	Value core.Value `json:"imm"`
}

func (i *ImmExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	return i.Value, nil
}

type ArrExpr struct {
	Value []RawExpr `json:"arr"`
}

func (i *ArrExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	vals := make([]core.Value, len(i.Value))
	for idx, v := range i.Value {
		ev, err := v.Evaluate(ctx)
		if err != nil {
			return core.U(), err
		}
		vals[idx] = ev
	}
	return core.V(vals), nil
}

type ObjExpr struct {
	Value map[string]RawExpr `json:"obj"`

	// field keys in sorted order
	keys []string
}

func (i *ObjExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	keys := i.keys
	if len(keys) != len(i.Value) {
		keys = slices.Sorted(maps.Keys(i.Value))
	}
	obj := make(core.ValueMap, len(i.Value))
	for _, k := range keys {
		v := i.Value[k]
		ev, err := v.Evaluate(ctx)
		if err != nil {
			return core.U(), err
		}
		if ev.IsUndefined() {
			return core.U(), nil
		}
		obj[k] = ev
	}
	return core.V(obj), nil
}

type SymExpr struct {
	Index int `json:"sym"`
}

func (s *SymExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	return ctx.Slots[s.Index], nil
}

type IdxExpr struct {
	Index RawExpr `json:"idx"`
	From  RawExpr `json:"from"`
}

func (i *IdxExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	from, err := i.From.Evaluate(ctx)
	if err != nil {
		return core.U(), err
	}
	idx, err := i.Index.Evaluate(ctx)
	if err != nil {
		return core.U(), err
	}
	return evaluateAccess(ctx, from, idx, "")
}

type SelExpr struct {
	Path  string    `json:"path"`
	From  RawExpr   `json:"from"`
	Exprs []RawExpr `json:"$,omitempty"`

	// pre-split path
	keys []string
}

func (s *SelExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	curr, err := s.From.Evaluate(ctx)
	if err != nil {
		return core.U(), err
	}

	exprIdx := 0
	for _, key := range s.keys {
		if curr.IsUndefined() {
			return core.U(), nil // propagate undefined
		}
		if key == "$" {
			val, err := s.Exprs[exprIdx].Evaluate(ctx)
			if err != nil {
				return core.U(), err
			}
			curr, err = evaluateAccess(ctx, curr, val, s.Path)
			if err != nil {
				return curr, err
			}
			exprIdx++
		} else {
			curr, err = evaluateFieldAccess(ctx, curr, key, s.Path)
			if err != nil {
				return curr, err
			}
		}
	}

	return curr, nil
}

func (ctx *EvaluationContext) diagnose(level diag.Level, origin, format string, args ...any) error {
	if !ctx.Diag.Policy.Wants(level) {
		return nil
	}
	return ctx.Diag.Report(diag.Diagnostic{
		Level:   level,
		Message: fmt.Sprintf(format, args...),
		Origin:  origin,
	})
}

func (ctx *EvaluationContext) operandMismatch(op *Op, lval, rval core.Value) error {
	ctx.Slots[*op.Out] = core.U()
	return ctx.diagnose(diag.LevelNote, string(op.Kind),
		"operator '%s' cannot be applied to %s and %s", binaryOpSymbols[op.Kind],
		describe(lval),
		describe(rval),
	)
}

func evaluateFieldAccess(ctx *EvaluationContext, target core.Value, key, path string) (core.Value, error) {
	obj, ok := target.AsObject()
	if !ok {
		return core.U(), ctx.diagnose(diag.LevelNote, path,
			"cannot access field %q of %s", key, describe(target))
	}
	val, exists := obj[key]
	if !exists {
		return core.U(), nil
	}
	return val, nil
}

func evaluateAccess(ctx *EvaluationContext, target, key core.Value, path string) (core.Value, error) {
	if target.IsUndefined() || key.IsUndefined() {
		return core.U(), nil
	}
	if arr, ok := target.AsArray(); ok {
		idx, ok := key.AsIndex()
		if !ok {
			return core.U(), ctx.diagnose(diag.LevelNote, path,
				"array index must be an integer, got %s", describe(key))
		}
		if idx < 0 || idx >= len(arr) {
			return core.U(), nil
		}
		return arr[idx], nil
	}
	if obj, ok := target.AsObject(); ok {
		k, ok := key.AsString()
		if !ok {
			return core.U(), ctx.diagnose(diag.LevelNote, path,
				"object key must be a string, got %s", describe(key))
		}
		val, exists := obj[k]
		if !exists {
			return core.U(), nil
		}
		return val, nil
	}
	return core.U(), ctx.diagnose(diag.LevelNote, path,
		"cannot index into %s with %s", describe(target), describe(key))
}

type SignalExpr struct {
	Name string    `json:"signal"`
	Args []RawExpr `json:"args"`
	When *RawExpr  `json:"when,omitempty"`
}

func (s *SignalExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	if s.When != nil {
		val, err := (*s.When).Evaluate(ctx)
		if err != nil {
			return core.U(), err
		}
		condBool, ok := val.AsBool()
		if !ok && !val.IsUndefined() {
			if err := ctx.diagnose(diag.LevelNote, s.Name,
				"signal condition must be a bool, got %s", describe(val)); err != nil {
				return core.U(), err
			}
		}
		if !condBool {
			return core.U(), nil // do not emit signal if condition is false or undefined
		}
	}
	args := make([]any, len(s.Args))
	for i, arg := range s.Args {
		val, err := arg.Evaluate(ctx)
		if err != nil {
			return core.U(), err
		}
		args[i] = val.ToRaw()
	}

	ctx.Emissions = append(ctx.Emissions, EmittedSignal{
		Name: s.Name,
		Args: args,
	})
	return core.U(), nil
}

type EmittedSignal struct {
	Name string `json:"name"`
	Args []any  `json:"args"`
}

type CallFunc struct {
	Namespace string `json:"ns,omitempty"`
	Name      string `json:"name"`
}

func (c *CallFunc) String() string {
	if c.Namespace == "" {
		return c.Name
	}
	return c.Namespace + "::" + c.Name
}

type CallExpr struct {
	Func CallFunc  `json:"call"`
	Args []RawExpr `json:"args"`
}

// maps each call in a ruleset to its resolved function, it is kept apart from
// the ruleset so that one ruleset can be evaluated with different registries
type Funcs map[*CallExpr]*types.Func

func (ctx *EvaluationContext) resolve(c *CallExpr) (*types.Func, error) {
	fn, ok := ctx.Funcs[c]
	if !ok && ctx.Funcs == nil {
		fn, ok = registry.Global().Get(c.Func.Namespace, c.Func.Name)
	}
	if !ok {
		return nil, diag.Haltf("undefined function '%s'", c.Func.String())
	}
	return fn, nil
}

func (c *CallExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	args := make([]core.Value, len(c.Args))
	for i, arg := range c.Args {
		val, err := arg.Evaluate(ctx)
		if err != nil {
			return core.U(), err
		}
		args[i] = val
	}

	fn, err := ctx.resolve(c)
	if err != nil {
		return core.U(), err
	}

	// short-circuit to undefined if any required argument is undefined
	// skip functions that intentionally consume undefined
	if !fn.AcceptsUndefined {
		for i, arg := range args {
			if arg.IsUndefined() && i < len(fn.Args) && fn.Args[i].Required {
				return core.U(), nil
			}
		}
	}

	// an argument of the wrong type, possible with dynamic data the type
	// checker cannot see, makes the call undefined
	for i, arg := range args {
		if i >= len(fn.Args) || arg.IsUndefined() || types.Matches(fn.Args[i].Type, arg) {
			continue
		}
		return core.U(), ctx.diagnose(diag.LevelNote, fn.FullPath(),
			"expected %v for '%s' argument, got %s", fn.Args[i].Type, fn.Args[i].Name, describe(arg))
	}

	val, err := fn.Fn(args)
	if err == nil {
		return val, nil
	}
	if diag.IsHalt(err) {
		var abort *diag.AbortError
		if errors.As(err, &abort) {
			return core.U(), err
		}
		return core.U(), fmt.Errorf("%v: %w", fn.FullPath(), err)
	}

	return core.U(), ctx.diagnose(diag.LevelOf(err), fn.FullPath(), "%s", err)
}

type LambdaParams struct {
	SymIndex int `json:"sym"`
}

type LambdaExpr struct {
	Params []LambdaParams `json:"params"`
	Ops    []Op           `json:"ops"`
}

func (le *LambdaExpr) Evaluate(ctx *EvaluationContext) (core.Value, error) {
	lambda := core.Lambda{
		Fn: func(args []core.Value) (core.Value, error) {
			return le.Invoke(ctx, args)
		},
	}
	return core.V(&lambda), nil
}

func (le *LambdaExpr) Invoke(ctx *EvaluationContext, args []core.Value) (core.Value, error) {
	if ctx.Tracer == nil {
		return le.invoke(ctx, args)
	}
	ctx.Tracer.Enter(TraceNode{Kind: NodeLambda, Expr: le, Args: args})
	val, err := le.invoke(ctx, args)
	ctx.Tracer.Exit(val, err)
	return val, err
}

func (le *LambdaExpr) invoke(ctx *EvaluationContext, args []core.Value) (core.Value, error) {
	if len(args) < len(le.Params) {
		return core.U(), diag.Haltf("lambda expects %d argument(s), got %d", len(le.Params), len(args))
	}
	for i, p := range le.Params {
		slotIdx := p.SymIndex
		ctx.Slots[slotIdx] = args[i]
	}

	var lastOut *int
	for i := range le.Ops {
		op := &le.Ops[i]
		if err := op.Execute(ctx); err != nil {
			return core.U(), err
		}
		if op.Out != nil {
			lastOut = op.Out
		}
	}

	if lastOut != nil {
		return ctx.Slots[*lastOut], nil
	}
	return core.U(), nil
}

type OpKind string

const (
	OpCopy   OpKind = "cp"
	OpAdd    OpKind = "add"
	OpSub    OpKind = "sub"
	OpMul    OpKind = "mul"
	OpDiv    OpKind = "div"
	OpMod    OpKind = "mod"
	OpAnd    OpKind = "and"
	OpOr     OpKind = "or"
	OpGt     OpKind = "gt"
	OpGte    OpKind = "gte"
	OpLt     OpKind = "lt"
	OpLte    OpKind = "lte"
	OpEq     OpKind = "eq"
	OpNeq    OpKind = "neq"
	OpIn     OpKind = "in"
	OpNot    OpKind = "not"
	OpSelect OpKind = "select"
	OpEmit   OpKind = "emit"
)

type Op struct {
	Kind OpKind    `json:"op"`
	Args []RawExpr `json:"args"`
	Out  *int      `json:"out,omitempty"`

	// interned opcode
	code opCode
}

func (op *Op) Execute(ctx *EvaluationContext) error {
	if ctx.Tracer == nil {
		return op.execute(ctx)
	}

	ctx.Tracer.Enter(TraceNode{Kind: NodeOp, Op: op})
	err := op.execute(ctx)

	var value core.Value
	if op.Out != nil {
		value = ctx.Slots[*op.Out]
	} else {
		value = core.U()
	}

	ctx.Tracer.Exit(value, err)
	return err
}

func (op *Op) execute(ctx *EvaluationContext) error {
	switch op.code {
	case opcCopy:
		val, err := op.Args[0].Evaluate(ctx)
		if err != nil {
			return err
		}
		ctx.Slots[*op.Out] = val
		return nil
	case opcAdd, opcSub, opcMul, opcDiv, opcMod, opcIn, opcAnd, opcOr, opcLt, opcGt, opcLte, opcGte, opcEq, opcNeq:
		return executeBinaryOp(op, ctx)
	case opcNot:
		val, err := op.Args[0].Evaluate(ctx)
		if err != nil {
			return err
		}
		if val.IsUndefined() {
			ctx.Slots[*op.Out] = core.U()
			return nil
		}
		b, ok := val.AsBool()
		if !ok {
			ctx.Slots[*op.Out] = core.U()
			return ctx.diagnose(diag.LevelNote, string(op.Kind),
				"operand of '!' must be a 'bool', got %s", describe(val))
		}
		ctx.Slots[*op.Out] = core.Bool(!b)
		return nil
	case opcSelect:
		condVal, err := op.Args[0].Evaluate(ctx)
		if err != nil {
			return err
		}
		if condVal.IsUndefined() {
			ctx.Slots[*op.Out] = core.U()
			return nil
		}
		condBool, ok := condVal.AsBool()
		if !ok {
			ctx.Slots[*op.Out] = core.U()
			return ctx.diagnose(diag.LevelNote, string(op.Kind),
				"condition must be a bool, got %s", describe(condVal))
		}
		idx := 1
		if !condBool {
			idx = 2
		}
		val, err := op.Args[idx].Evaluate(ctx)
		if err != nil {
			return err
		}
		ctx.Slots[*op.Out] = val
		return nil
	case opcEmit:
		_, err := op.Args[0].Evaluate(ctx)
		return err
	}
	return diag.Haltf("unknown operation '%s'", op.Kind)
}

func performFloatOp(l, r float64, op *Op, ctx *EvaluationContext) error {
	switch op.code {
	case opcAdd:
		ctx.Slots[*op.Out] = core.Num(l + r)
	case opcSub:
		ctx.Slots[*op.Out] = core.Num(l - r)
	case opcMul:
		ctx.Slots[*op.Out] = core.Num(l * r)
	case opcDiv:
		if r == 0 {
			ctx.Slots[*op.Out] = core.U() // div by zero is undefined
			return ctx.diagnose(diag.LevelWarning, string(op.Kind),
				"division of %v by zero", l)
		}
		ctx.Slots[*op.Out] = core.Num(l / r)
	case opcMod:
		// integer modulo on the truncated operands; NaN or operands outside the
		// int64 range are undefined, and a divisor in (-1, 1) truncates to
		// zero, so it is a modulo by zero as well
		if !core.InInt64Range(l) || !core.InInt64Range(r) {
			ctx.Slots[*op.Out] = core.U()
			return ctx.diagnose(diag.LevelWarning, string(op.Kind),
				"modulo operands must be within the int64 range, got %v and %v", l, r)
		}
		ri := int64(r)
		if ri == 0 {
			ctx.Slots[*op.Out] = core.U() // mod (div) by zero is undefined
			return ctx.diagnose(diag.LevelWarning, string(op.Kind),
				"modulo of %v by %v, which truncates to zero", l, r)
		}
		ctx.Slots[*op.Out] = core.Num(float64(int64(l) % ri))
	case opcLt:
		ctx.Slots[*op.Out] = core.Bool(l < r)
	case opcGt:
		ctx.Slots[*op.Out] = core.Bool(l > r)
	case opcLte:
		ctx.Slots[*op.Out] = core.Bool(l <= r)
	case opcGte:
		ctx.Slots[*op.Out] = core.Bool(l >= r)
	default:
		return diag.Haltf("invalid operation: %v %s %v", l, op.Kind, r)
	}
	return nil
}

func executeBinaryOp(op *Op, ctx *EvaluationContext) error {
	lval, err := op.Args[0].Evaluate(ctx)
	if err != nil {
		return err
	}
	rval, err := op.Args[1].Evaluate(ctx)
	if err != nil {
		return err
	}

	switch op.code {
	case opcAnd, opcOr:
		logic := kleeneAnd
		if op.code == opcOr {
			logic = kleeneOr
		}
		res, ok := logic(lval, rval)
		if !ok {
			return ctx.operandMismatch(op, lval, rval)
		}
		ctx.Slots[*op.Out] = res
		return nil
	}

	// if either side is undefined, result is undefined
	if lval.IsUndefined() || rval.IsUndefined() {
		ctx.Slots[*op.Out] = core.U()
		return nil
	}

	// handle operations that work on any type
	switch op.code {
	case opcEq:
		ctx.Slots[*op.Out] = core.Bool(core.SafeEquals(lval, rval))
		return nil
	case opcNeq:
		ctx.Slots[*op.Out] = core.Bool(!core.SafeEquals(lval, rval))
		return nil
	case opcIn:
		res := evaluateIn(lval, rval)
		ctx.Slots[*op.Out] = res
		if res.IsUndefined() {
			return ctx.operandMismatch(op, lval, rval)
		}
		return nil
	}

	// handle string operations
	if l, ok := lval.AsString(); ok {
		switch op.code {
		case opcAdd:
			r, ok := rval.AsString()
			if !ok {
				return ctx.operandMismatch(op, lval, rval)
			}
			ctx.Slots[*op.Out] = core.V(l + r)
			return nil
		case opcLt, opcGt, opcLte, opcGte:
			// lexicographic by byte (UTF-8 code point order)
			r, ok := rval.AsString()
			if !ok {
				return ctx.operandMismatch(op, lval, rval)
			}
			var res bool
			switch op.code {
			case opcLt:
				res = l < r
			case opcGt:
				res = l > r
			case opcLte:
				res = l <= r
			case opcGte:
				res = l >= r
			}
			ctx.Slots[*op.Out] = core.Bool(res)
			return nil
		default:
			return ctx.operandMismatch(op, lval, rval)
		}
	}

	l, lok := lval.Raw.(float64)
	r, rok := rval.Raw.(float64)
	if !lok || !rok {
		return ctx.operandMismatch(op, lval, rval)
	}
	return performFloatOp(l, r, op, ctx)
}

// Three-valued logical AND; false dominates (`false && undefined` is false).
// ok is false if an operand is neither a bool nor undefined.
func kleeneAnd(lval, rval core.Value) (res core.Value, ok bool) {
	lb, lok := lval.AsBool()
	rb, rok := rval.AsBool()
	if (lok && !lb) || (rok && !rb) {
		return core.Bool(false), true
	}
	if lval.IsUndefined() || rval.IsUndefined() {
		return core.U(), true
	}
	if lok && rok {
		return core.Bool(lb && rb), true
	}
	return core.U(), false
}

// Three-valued logical OR; true dominates (`true || undefined` is true).
// ok is false if an operand is neither a bool nor undefined.
func kleeneOr(lval, rval core.Value) (res core.Value, ok bool) {
	lb, lok := lval.AsBool()
	rb, rok := rval.AsBool()
	if (lok && lb) || (rok && rb) {
		return core.Bool(true), true
	}
	if lval.IsUndefined() || rval.IsUndefined() {
		return core.U(), true
	}
	if lok && rok {
		return core.Bool(lb || rb), true
	}
	return core.U(), false
}

func evaluateIn(l, r core.Value) core.Value {
	// array:  r has an element equal to l
	if arr, ok := r.AsArray(); ok {
		return core.Bool(contains(arr, l))
	}

	// string: l is a string and a substring of r
	key, ok := l.AsString()
	if !ok {
		return core.U()
	}
	if s, ok := r.AsString(); ok {
		return core.Bool(strings.Contains(s, key))
	}

	// object: l is a string and a key of r (a null value counts as present)
	if obj, ok := r.AsObject(); ok {
		_, exists := obj[key]
		return core.Bool(exists)
	}

	// any other combination is undefined
	return core.U()
}

func (w RawExpr) MarshalJSON() ([]byte, error) {
	return json.Marshal(w.Expr)
}

func (w *RawExpr) UnmarshalJSON(data []byte) error {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	switch {
	case probe["sym"] != nil:
		var e SymExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["imm"] != nil:
		var e ImmExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["arr"] != nil:
		var e ArrExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["obj"] != nil:
		var e ObjExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["idx"] != nil:
		var e IdxExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["path"] != nil:
		var e SelExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["signal"] != nil:
		var e SignalExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["call"] != nil:
		var e CallExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	case probe["ops"] != nil:
		var e LambdaExpr
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		w.Expr = &e
	default:
		return fmt.Errorf("unknown shape: %s", string(data))
	}
	return nil
}
