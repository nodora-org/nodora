package registry

import (
	"errors"
	"fmt"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/types"
)

// Describes a function implemented by the host application, in the JSON form
// shared by all language bindings.
type FuncSpec struct {
	Namespace  string        `json:"namespace"`
	Name       string        `json:"name"`
	Args       []FuncSpecArg `json:"args"`
	ReturnType string        `json:"returnType"`
}

type FuncSpecArg struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required *bool  `json:"required"` // defaults to true
}

// Builds the function described by the spec, implemented by fn. The result is
// never pure: host code must not be run by the optimizer at compile time.
func (s *FuncSpec) Func(fn func([]core.Value) (core.Value, error)) (types.Func, error) {
	if s.Name == "" {
		return types.Func{}, errors.New("function name is required")
	}

	returnType, err := types.Parse(s.ReturnType)
	if err != nil {
		return types.Func{}, fmt.Errorf("invalid returnType: %w", err)
	}

	args := make([]types.ArgSpec, len(s.Args))
	for i, arg := range s.Args {
		argType, err := types.Parse(arg.Type)
		if err != nil {
			return types.Func{}, fmt.Errorf("invalid args[%d].type: %w", i, err)
		}
		args[i] = types.ArgSpec{
			Name:     arg.Name,
			Type:     argType,
			Required: arg.Required == nil || *arg.Required,
		}
	}

	return types.Func{Name: s.Name, Args: args, ReturnType: returnType, Fn: fn}, nil
}

// Registers a host function. See FuncSpec.Func.
func (r *Registry) RegisterSpec(spec FuncSpec, fn func([]core.Value) (core.Value, error)) error {
	f, err := spec.Func(fn)
	if err != nil {
		return err
	}
	return r.Register(spec.Namespace, func() types.Func { return f })
}
