package schema

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestJSONRoundTrip(t *testing.T) {
	set, err := Compile(Source{Name: "sample.schema", Content: sampleSchema})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}

	var decoded Set
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !slices.Equal(decoded.Names(), set.Names()) {
		t.Fatalf("names: got %v, want %v", decoded.Names(), set.Names())
	}
	for _, name := range set.Names() {
		want, _ := set.Lookup(name)
		got, _ := decoded.Lookup(name)
		if !got.Equals(want) {
			t.Errorf("%s changed:\n got %s\nwant %s", name, data, want)
		}
	}
}

func TestJSONErrors(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{"unknown type", `{"A": {"fields": {"x": {"type": "Foo"}}}}`, `schemas.A.x: unknown type "Foo"`},
		{"quoted location", `{"A": {"fields": {"legacy-id": {"type": "Foo"}}}}`, `schemas.A["legacy-id"]: unknown type "Foo"`},
		{"recursive", `{"A": {"fields": {"x": {"type": {"array": "A"}}}}}`, `schemas.A.x: recursive type "A" is not supported`},
		{"builtin name", `{"string": {"fields": {}}}`, `schemas.string: "string" is a builtin type and cannot be declared`},
		{"missing fields", `{"A": {}}`, `schemas.A: object type must have "fields"`},
		{"unknown key", `{"A": {"fields": {}, "extra": 1}}`, `schemas.A: invalid object type`},
		{"missing field type", `{"A": {"fields": {"x": {}}}}`, `schemas.A.x: field must have a "type"`},
		{"empty type name", `{"A": {"fields": {"x": {"type": ""}}}}`, `schemas.A.x: missing type name`},
		{"empty union", `{"A": {"fields": {"x": {"type": {"union": []}}}}}`, `schemas.A.x: union must be a list of at least one type`},
		{"two kinds", `{"A": {"fields": {"x": {"type": {"array": "string", "union": ["string"]}}}}}`, `schemas.A.x: type must be a name or an object`},
		{"not a type", `{"A": {"fields": {"x": {"type": 1}}}}`, `schemas.A.x: type must be a name or an object`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var set Set
			err := json.Unmarshal([]byte(tt.json), &set)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSubset(t *testing.T) {
	set, err := Compile(Source{Name: "s", Content: `
		Address { city: string }
		Order { total: number }
		Applicant { home: Address, orders: array<Order | null> }
		Unused { x: string }`})
	if err != nil {
		t.Fatal(err)
	}

	sub, err := set.Subset("Applicant")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Address", "Applicant", "Order"}; !slices.Equal(sub.Names(), want) {
		t.Errorf("got %v, want %v", sub.Names(), want)
	}

	if _, err := set.Subset("Missing"); err == nil || err.Error() != `unknown schema "Missing"` {
		t.Errorf("got %v", err)
	}
}
