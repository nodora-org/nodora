package schema

import (
	"strings"
	"testing"

	"nodora.org/nodora/internal/ast"
	"nodora.org/nodora/pkg/types"
)

func TestCompile(t *testing.T) {
	// Applicant refers to Address, which is declared later in another file
	set, err := Compile(
		Source{Name: "a.schema", Content: `
			// comment
			Applicant {
			  id: string
			  age: number, email?: string
			  home: Address
			  tags: array<string>
			  any: array
			  orders: array<{ total: number }>
			  score: number|null
			  "legacy-id"?: string
			}`},
		Source{Name: "b.schema", Content: `Address { city: string }`},
	)
	if err != nil {
		t.Fatal(err)
	}

	if got := set.Names(); strings.Join(got, ",") != "Address,Applicant" {
		t.Errorf("names: %v", got)
	}

	applicant, ok := set.Lookup("Applicant")
	if !ok {
		t.Fatal("Applicant not found")
	}
	address, _ := set.Lookup("Address")

	want := map[string]struct {
		typ      string
		optional bool
	}{
		"id":        {"string", false},
		"age":       {"number", false},
		"email":     {"string", true},
		"home":      {"Address", false},
		"tags":      {"array<string>", false},
		"any":       {"array<any>", false},
		"orders":    {"array<{total: number}>", false},
		"score":     {"union<number|null>", false},
		"legacy-id": {"string", true},
	}
	if len(applicant.Fields) != len(want) {
		t.Fatalf("fields: %v", applicant.FieldNames())
	}
	for name, w := range want {
		f, ok := applicant.Field(name)
		if !ok {
			t.Errorf("missing field %q", name)
			continue
		}
		if f.Type.String() != w.typ || f.Optional != w.optional {
			t.Errorf("%s: got %s (optional %v), want %s (optional %v)", name, f.Type, f.Optional, w.typ, w.optional)
		}
	}

	if home, _ := applicant.Field("home"); home.Type != types.Type(address) {
		t.Error("home should be the declared Address type")
	}
}

func TestCompileErrors(t *testing.T) {
	cases := []struct {
		name    string
		sources []string
		want    string
	}{
		{"unknown type", []string{"A {\n  x: Strng\n}"}, `s0:2:6: unknown type "Strng"`},
		{"missing colon", []string{"A { x string }"}, `s0:1:7: expected ":", got "string"`},
		{"missing name", []string{"{ x: string }"}, `s0:1:1: expected type name, got "{"`},
		{"unclosed object", []string{"A { x: string"}, `expected field name, got end of file`},
		{"unclosed array", []string{"A { x: array<string }"}, `expected ">", got "}"`},
		{"unterminated string", []string{`A { "x: string }`}, "unterminated string"},
		{"unexpected character", []string{"A { x: string; }"}, `unexpected character ';'`},
		{"duplicate field", []string{"A { x: string, x: number }"}, `duplicate field "x"`},
		{"duplicate type", []string{"A { x: string }", "A { y: string }"}, `s1:1:1: type "A" is already declared at s0:1:1`},
		{"builtin name", []string{"A { x: string }\nstring { x: number }"}, `s0:2:1: "string" is a builtin type and cannot be declared`},
		{"self reference", []string{"A { a: A }"}, `recursive type "A" is not supported`},
		{"indirect recursion", []string{"A { b: array<B> }", "B { a: A|null }"}, "recursive type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sources := make([]Source, len(tc.sources))
			for i, content := range tc.sources {
				sources[i] = Source{Name: "s" + string(rune('0'+i)), Content: content}
			}
			_, err := Compile(sources...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestErrorSpan(t *testing.T) {
	span := func(line, col, endCol int) ast.Span {
		return ast.Span{Start: ast.Position{Line: line, Col: col}, End: ast.Position{Line: line, Col: endCol}}
	}
	cases := []struct {
		src  string
		want ast.Span
	}{
		{"A {\n  x: Foo\n}", span(2, 5, 8)},                 // identifier
		{"A {\n  x string\n}", span(2, 4, 10)},              // identifier where ":" was expected
		{"A {\n  \"a-b\" string\n}", span(2, 8, 14)},        // after a quoted field name
		{"A {\n  x: string\n  x: number\n}", span(3, 2, 3)}, // duplicate field
		{"A {\n  x; string\n}", span(2, 3, 4)},              // unexpected character
		{"A {\n  x?\n}", span(3, 0, 1)},                     // "}" where ":" was expected
		{"A {\n  \"x: string\n}", span(2, 2, 12)},           // unterminated string runs to the end of the line
		{"A {", span(1, 3, 3)},                              // end of file
	}
	for _, tc := range cases {
		_, err := Compile(Source{Name: "s", Content: tc.src})
		errs := Errors(err)
		if len(errs) == 0 {
			t.Errorf("%q: want an error, got %v", tc.src, err)
			continue
		}
		if got := errs[0].Span; got != tc.want {
			t.Errorf("%q: %s at %+v, want %+v", tc.src, errs[0].Message, got, tc.want)
		}
	}
}

func TestErrors(t *testing.T) {
	// two unknown types are reported together
	_, err := Compile(Source{Name: "app.schema", Content: "A {\n  x: Foo\n  y: Bar\n}"})
	errs := Errors(err)
	if len(errs) != 2 {
		t.Fatalf("want 2 errors, got %v", err)
	}
	want := Error{
		File:    "app.schema",
		Span:    ast.Span{Start: ast.Position{Line: 2, Col: 5}, End: ast.Position{Line: 2, Col: 8}},
		Message: `unknown type "Foo"`,
	}
	if *errs[0] != want {
		t.Errorf("got %+v, want %+v", *errs[0], want)
	}
	if errs[0].Error() != `app.schema:2:6: unknown type "Foo"` {
		t.Errorf("printed: %s", errs[0])
	}
	if errs[1].Span.Start.Line != 3 {
		t.Errorf("second error: %+v", *errs[1])
	}

	if Errors(nil) != nil {
		t.Error("Errors(nil) should be empty")
	}
}
