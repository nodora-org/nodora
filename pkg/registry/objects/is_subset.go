package objects

import (
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func isSubset() types.Func {
	return types.Func{
		Name:        "is_subset",
		Description: "Returns true if all key-value pairs in sub exist and are equal in super.",
		Args: []types.ArgSpec{
			{Name: "super", Description: "The superset object.", Type: types.ObjectType, Required: true},
			{Name: "sub", Description: "The subset object to check against.", Type: types.ObjectType, Required: true},
		},
		ReturnType: types.BoolType,
		Fn:         isSubsetImpl,
		Pure:       true,
	}
}

func isSubsetImpl(args []core.Value) (core.Value, error) {
	super := args[0]
	if super.IsUndefined() {
		return core.U(), nil
	}

	superVal, ok := super.AsObject()
	if !ok {
		return core.U(), diag.Note("expected object for 'super' argument, got %v", super.Type())
	}

	sub := args[1]
	if sub.IsUndefined() {
		return core.U(), nil
	}

	subVal, ok := sub.AsObject()
	if !ok {
		return core.U(), diag.Note("expected object for 'sub' argument, got %v", sub.Type())
	}

	for key, subValue := range subVal {
		if subValue.IsUndefined() {
			return core.V(false), nil
		}
		val, exists := superVal[key]
		if !exists {
			return core.V(false), nil
		}
		if !core.SafeEquals(val, subValue) {
			return core.V(false), nil
		}
	}

	return core.V(true), nil
}
