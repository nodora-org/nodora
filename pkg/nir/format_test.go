package nir

import (
	"math"
	"testing"

	"nodora.org/nodora/pkg/core"
)

func TestFormatNumber(t *testing.T) {
	for f, want := range map[float64]string{
		0:           "0",
		2:           "2",
		-1.5:        "-1.5",
		1234567:     "1234567",
		0.000001:    "0.000001",
		1e20:        "100000000000000000000",
		1e21:        "1e+21",
		0.0000001:   "1e-07",
		math.Inf(1): "+Inf",
	} {
		if got := formatNumber(f); got != want {
			t.Errorf("formatNumber(%v) = %q, want %q", f, got, want)
		}
	}
}

func TestDescribe(t *testing.T) {
	for _, tc := range []struct {
		v    core.Value
		want string
	}{
		{core.V("a"), `string "a"`},
		{core.V(1234567.0), "number 1234567"},
		{core.V(true), "bool true"},
		{core.V(nil), "null"},
		{core.V([]core.Value{core.V(1.0)}), "array"},
		{core.U(), "undefined"},
	} {
		if got := describe(tc.v); got != tc.want {
			t.Errorf("describe(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}
