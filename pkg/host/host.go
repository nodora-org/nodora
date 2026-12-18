package host

import (
	"errors"
	"fmt"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/registry"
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

// Registers the function described by the spec in r. See FuncSpec.Func.
func Register(r *registry.Registry, spec FuncSpec, fn func([]core.Value) (core.Value, error)) error {
	f, err := spec.Func(fn)
	if err != nil {
		return err
	}
	return r.Register(spec.Namespace, func() types.Func { return f })
}

// How a host function implemented in another language reports a problem, in
// the JSON form shared by all language bindings. A host replies with one of:
//
//	{"data": <value>}                     the result
//	{}                                    undefined
//	{"error": "msg"}                      an error diagnostic; the call is undefined
//	{"error": "msg", "level": "warning"}  a diagnostic at that level (note, warning or error)
//	{"halt": "msg"}                       stops evaluation
//
// Error is the error part of such a reply: all but the data, which each
// binding decodes in its own way. It is not itself an error, since its zero
// value means there is none; Err gives the error.
type Error struct {
	Error *string     `json:"error,omitempty"`
	Level *diag.Level `json:"level,omitempty"`
	Halt  *string     `json:"halt,omitempty"`
}

// The error the host function returns for the reply, or nil if it reports none.
func (r Error) Err() error {
	switch {
	case r.Halt != nil:
		return &diag.Halt{Err: errors.New(*r.Halt)}
	case r.Error != nil:
		err := errors.New(*r.Error)
		if r.Level != nil {
			return &diag.Error{Level: *r.Level, Err: err}
		}
		return err
	case r.Level != nil:
		return diag.Haltf(`malformed host function response: "level" without "error"`)
	}
	return nil
}
