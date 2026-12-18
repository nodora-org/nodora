package types

import "nodora.org/nodora/pkg/core"

// Reports whether a defined value has type t at runtime. The check is
// shallow: an array matches any array type and an object any record type,
// whatever their elements or fields hold.
func Matches(t Type, v core.Value) bool {
	switch tt := t.(type) {
	case nil, *TypeVar:
		return true
	case *SimpleType:
		switch tt.kind {
		case StringKind:
			_, ok := v.Raw.(string)
			return ok
		case NumberKind:
			_, ok := v.Raw.(float64)
			return ok
		case BoolKind:
			_, ok := v.Raw.(bool)
			return ok
		case ObjectKind:
			_, ok := v.AsObject()
			return ok
		case NullKind:
			return v.IsNull()
		case LambdaKind:
			_, ok := v.AsLambda()
			return ok
		default:
			return true // any, unknown
		}
	case *ArrayType:
		_, ok := v.AsArray()
		return ok
	case *RecordType:
		_, ok := v.AsObject()
		return ok
	case *LambdaType:
		_, ok := v.AsLambda()
		return ok
	case *UnionType:
		for _, member := range tt.Types {
			if Matches(member, v) {
				return true
			}
		}
		return false
	default:
		return true
	}
}
