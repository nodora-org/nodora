package schema

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/types"
)

const sampleSchema = `
Address {
  city: string
  zip?: string | null
}

Sample {
  age: number
  home: Address
  tags: array<string>
  meta: { active: bool, extra: any }
  "legacy-id"?: string
}`

func sampleType(t *testing.T) *types.RecordType {
	t.Helper()
	set, err := Compile(Source{Name: "sample.schema", Content: sampleSchema})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := set.Lookup("Sample")
	return r
}

func TestValidate(t *testing.T) {
	v := NewValidator(sampleType(t))

	valid := `{
		"age": 30,
		"home": { "city": "Springfield", "zip": null },
		"tags": ["a"],
		"meta": { "active": true, "extra": [1, "x"] },
		"unlisted": 1
	}`

	tests := []struct {
		name  string
		input string
		want  []string // nil means valid
	}{
		{name: "valid", input: valid},
		{name: "optional fields missing", input: `{
			"age": 1, "home": { "city": "x" }, "tags": [], "meta": { "active": false, "extra": null }
		}`},
		{name: "wrong types", input: `{
			"age": "30", "home": { "city": 1, "zip": 5 }, "tags": ["a", 2],
			"meta": { "active": "yes", "extra": 1 }, "legacy-id": 7
		}`, want: []string{
			`input.age: expected number, got string`,
			`input.home.city: expected string, got number`,
			`input.home.zip: expected union<string|null>, got number`,
			`input["legacy-id"]: expected string, got number`,
			`input.meta.active: expected bool, got string`,
			`input.tags[1]: expected string, got number`,
		}},
		{name: "missing fields", input: `{ "home": {}, "tags": [], "meta": { "active": true } }`, want: []string{
			`input.age: missing required field`,
			`input.home.city: missing required field`,
			`input.meta.extra: missing required field`,
		}},
		{name: "wrong shapes", input: `{ "age": 1, "home": "x", "tags": {}, "meta": null }`, want: []string{
			`input.home: expected Address, got string`,
			`input.meta: expected {active: bool, extra: any}, got null`,
			`input.tags: expected array<string>, got object`,
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var input core.ValueMap
			if err := json.Unmarshal([]byte(tt.input), &input); err != nil {
				t.Fatal(err)
			}
			err := v.Validate(input)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			validationErr, ok := err.(*ValidationError)
			if !ok {
				t.Fatalf("want a ValidationError, got %v", err)
			}
			var got []string
			for _, fe := range validationErr.Errors {
				got = append(got, fe.Error())
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("errors:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestFieldError(t *testing.T) {
	v := NewValidator(sampleType(t))
	var input core.ValueMap
	if err := json.Unmarshal([]byte(`{
		"age": 1, "home": { "city": "x" }, "tags": ["a", "b", 3], "meta": { "active": true }
	}`), &input); err != nil {
		t.Fatal(err)
	}
	err := v.Validate(input)

	var fe *FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("want a FieldError, got %v", err)
	}
	if !fe.Missing() || !slices.Equal(fe.Path, Path{"meta", "extra"}) {
		t.Errorf("first error: %+v", fe)
	}

	second := err.(*ValidationError).Errors[1]
	if !slices.Equal(second.Path, Path{"tags", 2}) || second.Expected != types.StringType || second.Got != "number" {
		t.Errorf("second error: %+v", second)
	}
	if second.Missing() {
		t.Error("a wrong value is not missing")
	}

	if got := (Path{"orders", 1, "legacy-id"}).String(); got != `input.orders[1]["legacy-id"]` {
		t.Errorf("path: %s", got)
	}
}

func TestValidateNestedUnion(t *testing.T) {
	// records inside unions and arrays of arrays are checked all the way down
	set, err := Compile(Source{Name: "s", Content: "A { x: array<array<number>> | { y: string } }"})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := set.Lookup("A")
	v := NewValidator(r)

	for _, valid := range []string{`{"x": [[1], []]}`, `{"x": {"y": "a"}}`} {
		var input core.ValueMap
		_ = json.Unmarshal([]byte(valid), &input)
		if err := v.Validate(input); err != nil {
			t.Errorf("%s: %v", valid, err)
		}
	}
	var input core.ValueMap
	_ = json.Unmarshal([]byte(`{"x": [[1, "2"]]}`), &input)
	want := "input.x: expected union<array<array<number>>|{y: string}>, got array"
	if err := v.Validate(input); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want %s", err, want)
	}
}
