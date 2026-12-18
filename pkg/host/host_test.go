package host_test

import (
	"encoding/json"
	"strings"
	"testing"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/host"
	"nodora.org/nodora/pkg/registry"
)

func noop([]core.Value) (core.Value, error) { return core.U(), nil }

func TestRegister(t *testing.T) {
	r := registry.New()
	var spec host.FuncSpec
	src := `{"namespace": "spec_test", "name": "f", "returnType": "array<string|number>",
		"args": [{"name": "a", "type": "string"}, {"name": "b", "type": "any", "required": false}]}`
	if err := json.Unmarshal([]byte(src), &spec); err != nil {
		t.Fatal(err)
	}
	if err := host.Register(r, spec, noop); err != nil {
		t.Fatal(err)
	}

	fn, ok := r.Get("spec_test", "f")
	if !ok {
		t.Fatal("function not registered")
	}
	want := "spec_test::f(a: string, b: any?) -> array<union<string|number>>"
	if got := fn.Signature(); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if fn.Pure {
		t.Error("host functions must not be pure")
	}
	if err := host.Register(r, spec, noop); err == nil {
		t.Error("expected an error registering a duplicate")
	}
}

func TestRegisterInvalid(t *testing.T) {
	r := registry.New()
	tests := map[string]host.FuncSpec{
		"name is required":     {ReturnType: "any"},
		"invalid returnType":   {Name: "f", ReturnType: "nope"},
		"invalid args[0].type": {Name: "f", ReturnType: "any", Args: []host.FuncSpecArg{{Name: "a"}}},
	}
	for want, spec := range tests {
		spec.Namespace = "spec_invalid"
		err := host.Register(r, spec, noop)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got error %v, want %q", err, want)
		}
	}
	if _, ok := r.GetNamespace("spec_invalid"); ok {
		t.Error("invalid specs must not create a namespace")
	}
}

func TestHostError(t *testing.T) {
	str := func(s string) *string { return &s }
	level := func(l diag.Level) *diag.Level { return &l }

	if err := (host.Error{}).Err(); err != nil {
		t.Errorf("an empty reply: got %v, want none", err)
	}
	for name, tc := range map[string]struct {
		host  host.Error
		level diag.Level
		halt  bool
	}{
		"error":              {host: host.Error{Error: str("boom")}, level: diag.LevelError},
		"error with a level": {host: host.Error{Error: str("odd"), Level: level(diag.LevelNote)}, level: diag.LevelNote},
		"halt":               {host: host.Error{Halt: str("stop")}, halt: true},
		"halt and error":     {host: host.Error{Halt: str("stop"), Error: str("x")}, halt: true},
		"level alone":        {host: host.Error{Level: level(diag.LevelNote)}, halt: true},
	} {
		err := tc.host.Err()
		switch {
		case err == nil:
			t.Errorf("%s: got no error", name)
		case diag.IsHalt(err) != tc.halt:
			t.Errorf("%s: got %v, want halt %v", name, err, tc.halt)
		case !tc.halt && diag.LevelOf(err) != tc.level:
			t.Errorf("%s: got level %v, want %v", name, diag.LevelOf(err), tc.level)
		}
	}
}
