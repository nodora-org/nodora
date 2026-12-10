package types

import "testing"

func TestRecordType(t *testing.T) {
	address := NewRecordType("Address", map[string]Field{
		"city": {Type: StringType},
		"zip":  {Type: StringType, Optional: true},
	})
	cityOnly := NewRecordType("", map[string]Field{"city": {Type: StringType}})
	numericCity := NewRecordType("", map[string]Field{"city": {Type: NumberType}})

	cases := []struct {
		name string
		to   Type
		from Type
		want bool
	}{
		{"object accepts record", ObjectType, address, true},
		{"object array accepts record array", NewArrayType(ObjectType), NewArrayType(address), true},
		{"record accepts plain object", address, ObjectType, true},
		{"record accepts unknown", address, UnknownType, true},
		{"record accepts itself", address, address, true},
		{"optional field may be missing", address, cityOnly, true},
		{"required field must be present", cityOnly, NewRecordType("", nil), false},
		{"field types must match", address, numericCity, false},
		{"record rejects string", address, StringType, false},
		{"string rejects record", StringType, address, false},
		{"union with record", NewUnionType(address, NullType), address, true},
	}
	for _, tc := range cases {
		if got := tc.to.IsAssignableFrom(tc.from); got != tc.want {
			t.Errorf("%s: %s.IsAssignableFrom(%s) = %v", tc.name, tc.to, tc.from, got)
		}
	}

	if address.Kind() != ObjectKind {
		t.Errorf("record kind: %v", address.Kind())
	}
	if got := address.String(); got != "Address" {
		t.Errorf("named string: %s", got)
	}
	if got := address.Fields["city"].Type.String() + " " + NewRecordType("", address.Fields).String(); got != "string {city: string, zip?: string}" {
		t.Errorf("anonymous string: %s", got)
	}
	if !address.Equals(address) {
		t.Error("a record should equal itself")
	}
	if address.Equals(cityOnly) {
		t.Error("records with different fields should not be equal")
	}
	if !cityOnly.Equals(NewRecordType("", map[string]Field{"city": {Type: StringType}})) {
		t.Error("anonymous records with the same fields should be equal")
	}
}
